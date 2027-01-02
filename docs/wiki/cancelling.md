Checked against v0.5.0. Polling and cancel were checked against the code after it.

# Cancelling a job

## Short answer

- Press Cancel at GitHub. GitHub sends the runner a `JobCancellation` message, and actr stops that job and no other.
- actr sends SIGKILL to the running step's process group and, on macOS, Linux and Android, to the step's child processes that left the group. A process survives this only if it left the group and is no longer a child of the step. One exception: on Linux with cgroup limits active (see item 6).
- Measured at GitHub, once in each run mode on macOS: the step and its child process were gone at most 7 s after the cancel request, and GitHub showed the job as cancelled after 12 s.

## What the code does

1. **The cancel message.** actr keeps polling during a job, with status `Busy` when it has no free slot ([runner-states.md](runner-states.md)). Both loops (`RepoWorker.runLoop` in `internal/supervisor/worker.go`, and `runJobLoop` in `cmd/actr/run_loop.go`) read the job ID from a `JobCancellation` message and cancel that job (`JobCancels` in `internal/engine/jobcancel.go`). They log "job cancelled by GitHub" with the job ID. A message for a job that does not run here is ignored.

2. **Lease renewal is the second path.** `startLeaseRenewal` in `internal/engine/coordinator.go` starts from `ExecuteJob` after the workspace is ready, and stops when `ExecuteJob` returns, so the lease is also renewed while cleanup steps and post hooks run, until a renewal says the job is gone. It needs a Run Service client, Run Service URL, plan ID and job ID.
   - Interval: 50 s, set as the default in `NewCoordinator`. No non-test code calls `WithRenewInterval`.
   - Each tick calls `RunServiceClient.RenewJob` (`internal/protocol/runservice.go`) with a 30 s timeout.
   - `IsJobCancelledOrGoneError` (`internal/protocol/broker.go`) is true for HTTP 404, 409 or 410, or for an error text that contains "cancelled", "canceled" or "expired". The error text includes the server's answer, so a 401 or 5xx with such a word counts too. Execution is cancelled on the first such error.
   - `IsUnauthorizedError` (HTTP 401): execution is cancelled after three unauthorized answers in a row. A successful renewal resets the count.
   - Any other error (5xx, timeout, network) is ignored and resets the count. Renewal keeps going.
   - When it cancels, it adds `::warning::Job lease lost or cancelled on server` to the monitor's step log (`NotifyJobStepLog`). The line has no step ID. The web run view can show it live, with no step selected. `actr monitor` does not show it, and it is not saved to `history.db` or `daemon.log`. Read from code; not observed.

3. **The cancel reaches the running step.** Both paths cancel the job context, and the running step uses that context. On the host driver (`internal/driver/host/host.go`), `cmd.Cancel` calls `killProcessGroup` (`proc_unix.go`), which sends SIGKILL to `-pid`. The step shell is started with `Setpgid`, so its whole group dies at once. Child processes in other groups are listed before that and killed one by one (`KillProcessGroup` in `internal/platform/proctree_kill_unix.go`). `cmd.WaitDelay` is 5 s.

4. **After a cancel only cleanup runs.** `executeJobStep` sets `jobCancelled`. A step runs only if its condition calls a status function and evaluates to true, for example `always()`, `cancelled()` or `!success()` (`shouldExecuteStep` in `internal/engine/expression.go`). Those steps and the post hooks run on `context.WithoutCancel` (`internal/engine/coordinator.go`). Each such step gets its own 5-minute limit. All post hooks share one 5-minute limit. The cancel does not stop them. A repo `limits.timeout` cancels the job through the same kill path.

5. **Daemon shutdown (SIGTERM or Ctrl-C).**
   - Single runner: `cmd/actr/main.go` ties SIGINT and SIGTERM to the command context, and the job context comes from it. The running step's group is killed at once.
   - Multi-repo: `Supervisor.Start` (`internal/supervisor/supervisor.go`) stops polling, gives running jobs 10 s to finish, then cancels the job context and waits up to 11 s for workers to wind down.

6. **What is not killed.**
   - Processes left behind by a step that has already ended, until the job ends. The kill in item 3 applies only to the step whose context was cancelled. At the end of the job, actr kills the group of each earlier step whose output is still open (`Background.Close` in `internal/platform/background.go`; not on Windows). A program with its output in a file is not killed, unless another program of the same step keeps the output open.
   - Processes in another group whose parent ended before the cancel, so that they are no longer children of the step (for example a daemon that forks twice), and processes that start while actr is killing.
   - Exception to both: on Linux, if `limits:` sets `cpu`, `memory` or `pids` and cgroup v2 setup works, a host `run:` step's cgroup is cleaned when the step ends, or at the end of the job if the step's output is still open then. That kills the processes left in it, including these (`internal/driver/host/limits_linux.go`). Checked in a Linux container with cgroup v2.
   - Docker steps: `CleanupJob` in `internal/driver/docker/docker.go` force-removes the container at job end. How fast is not checked.

## Certain, and only reported

- Certain from code: items 1 to 6.
- Observed at GitHub: the `if: always()` step ran after the cancel, and the next queued job started on the same runner.

## How to stop a job on the machine

These commands act on this machine, but they can change the result that actr reports to GitHub.

**1. Find the step shells.**

```
ps -axo pid,ppid,pgid,etime,command | grep "[s]tep_"
```

A step shell is its own process group leader, so its PGID equals its PID. A Node action does not show up here. Look for a `node` process whose parent is the runner; it leads its own group, too.

**2. End one step.** Sends SIGKILL to that step's group. actr treats this as a failed step, not a cancel. Later steps with `failure()`, `!success()` or `always()` can still run, and so can post hooks. actr then reports the job as failed. If the job was already cancelled at GitHub, what GitHub shows then is not checked.

```
kill -KILL -- -<PGID>
```

**3. Stop the runner.** Stops the daemon. Running jobs are handled as in item 5. actr then tries to report a cancelled job to GitHub as cancelled, and its cleanup steps can still run. Post hooks are skipped. Read from code; not tried.

```
actr runner stop
```

Single runner: the running step is killed at once. Multi-repo: a foreground daemon gives running jobs 10 s first. Do not count on these 10 s with the service: the systemd unit keeps the default `KillMode=control-group`, which signals the steps together with the daemon, and launchd kills the daemon after a time of its own. Not tested. For a foreground daemon, find its PID and send SIGTERM:

```
ps -axo pid,command | grep "[a]ctr run "
kill -TERM <PID>
```

Check with step 4 that no step is left.

**4. Check that nothing is left.**

```
ps -axo pid,ppid,pgid,etime,command | grep -E "[a]ctr run |[s]tep_"
```

No output: no daemon and no step shell. Then check the group from step 1:

```
ps -ax -o pid=,pgid=,rss=,command= | awk -v g=<PGID> '$2==g'
```

No output: the group is gone. Processes that left their group are not listed by this. Find them by name:

```
pgrep -fl <name-of-process>
```

For Docker steps, run `docker ps`. If a container from a job is still there, remove it with `docker rm -f <container-id>`.

**5. Dashboard.** `actr web stop` stops only the dashboard service, and `Ctrl+C` stops `actr web` in a terminal. Neither touches the runner or its jobs.

## Known limits

- A cancel that arrives after a job was received, but before actr has its details from GitHub, is missed. So is one for a job that still waits for a slot. Lease renewal notices it later: GitHub ends a cancelled job after five minutes, and the next renewal fails.
- The same holds while the daemon stops and waits for running jobs, because it does not poll then.
- Ending an open poll to change the status could lose a message that GitHub sent at that moment. With the global limit, one repository's job also ends the other repositories' polls, so this can hit a job offered to them. Whether GitHub offers such a job again has not been checked.
- actr does not kill processes that left the step's group and are no longer its children. Processes left by an earlier step are killed at the end of the job only while that step's output is still open (exception: Linux cgroup limits, item 6).
- After a cancel, each cleanup step can run for up to 5 minutes. Post hooks share 5 minutes.
- Not checked: what the OS service manager does to child processes when the service stops.
