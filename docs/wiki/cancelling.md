Checked against v0.5.0.

# Cancelling a job

## Short answer

- Pressing Cancel at GitHub stops the running step late, after about five to six minutes. Until then the step keeps running. That is not a hang.
- GitHub sends its runners a `JobCancellation` message, and actr does not handle it: with all slots in use it does not poll, and with a free slot it skips the message.
- actr notices a cancel only when a lease renewal fails. [GitHub ends a cancelled job by force after five minutes](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-cancellation), and actr renews every 50 seconds, so the next renewal after that fails.
- When actr acts, it sends SIGKILL to the running step's process group. Processes outside that group are not killed by this. One exception: on Linux with cgroup limits active (see item 6).

## What the code does

1. **No broker messages during a job.** The poll loops (`RepoWorker.runLoop` in `internal/supervisor/worker.go`, and the loop in `cmd/actr/run.go`) poll only when no job holds their slot. A message that is not a job request (`RunnerJobRequest` or `PipelineAgentJobRequest`) is skipped. It is not acknowledged, and no job is stopped. No code maps a broker message to a cancel. GitHub's own runner does (`Runner.cs` in `actions/runner`).

2. **Lease renewal is the only cancel path.** `startLeaseRenewal` in `internal/engine/coordinator.go` starts from `ExecuteJob` after the workspace is ready, and stops when `ExecuteJob` returns. It needs a Run Service client, Run Service URL, plan ID and job ID. Without them actr does not renew, so it cannot notice a cancel.
   - Interval: 50 s, set as the default in `NewCoordinator`. No non-test code calls `WithRenewInterval`.
   - Each tick calls `RunServiceClient.RenewJob` (`internal/protocol/runservice.go`) with a 30 s timeout.
   - `IsJobCancelledOrGoneError` (`internal/protocol/broker.go`) is true for HTTP 404, 409 or 410, or for an error text that contains "cancelled", "canceled" or "expired". The error text includes the server's answer, so a 401 or 5xx with such a word counts too. Execution is cancelled on the first such error.
   - `IsUnauthorizedError` (HTTP 401): execution is cancelled after three unauthorized answers in a row. A successful renewal resets the count.
   - Any other error (5xx, timeout, network) is ignored and resets the count. Renewal keeps going.
   - Delay: with a cancelled-or-gone error, up to 50 s after the server starts answering with it, plus the time of that call. With HTTP 401, three renewals are needed: up to 150 s, plus call time.
   - When it cancels, it adds `::warning::Job lease lost or cancelled on server` to the monitor's step log (`NotifyJobStepLog`). The line has no step ID. The web run view can show it live, with no step selected. `actr monitor` does not show it, and it is not saved to `history.db` or `daemon.log`. Read from code; not observed.

3. **The cancel reaches the running step.** `cancelExec` cancels the job context, and the running step uses that context. On the host driver (`internal/driver/host/host.go`), `cmd.Cancel` calls `killProcessGroup` (`proc_unix.go`), which sends SIGKILL to `-pid`. The step shell is started with `Setpgid`, so its whole group dies at once. `cmd.WaitDelay` is 5 s.

4. **After a cancel only cleanup runs.** `executeJobStep` sets `jobCancelled`. A step runs only if its condition calls a status function and evaluates to true, for example `always()`, `cancelled()` or `!success()` (`shouldExecuteStep` in `internal/engine/expression.go`). Those steps and the post hooks run on `context.WithoutCancel` (`internal/engine/coordinator.go`). Each such step gets its own 5-minute limit. All post hooks share one 5-minute limit. The cancel does not stop them. A repo `limits.timeout` cancels the job through the same kill path.

5. **Daemon shutdown (SIGTERM or Ctrl-C).**
   - Single runner: `cmd/actr/main.go` ties SIGINT and SIGTERM to the command context, and the job context comes from it. The running step's group is killed at once.
   - Multi-repo: `Supervisor.Start` (`internal/supervisor/supervisor.go`) stops polling, gives running jobs 30 s to finish, then cancels the job context and waits up to 3 s for workers to wind down.

6. **What is not killed.**
   - Processes left behind by a step that has already ended. After the step shell exits, the host driver does not kill its group. The kill in item 3 applies only to the step whose context was cancelled. `CleanupJob` on the host driver only clears limits.
   - Processes that moved to another process group (`setsid`, `setpgid`) during the running step.
   - Exception to both: on Linux, if `limits:` sets `cpu`, `memory` or `pids` and cgroup v2 setup works, a host `run:` step's cgroup is cleaned when its shell exits. That kills the processes left in it, including ones that left the process group (`internal/driver/host/limits_linux.go`). Not checked on a machine.
   - Docker steps: `CleanupJob` in `internal/driver/docker/docker.go` force-removes the container at job end. How fast is not checked.

## Certain, and only reported

- Certain from code: items 1 to 6.
- Observed once on v0.5.0: a job ended as cancelled four to five minutes after Cancel, and its later steps were skipped. This fits the five minutes at GitHub plus the next renewal.
- Not checked: whether `always()` steps can still upload anything. They start only after GitHub has already ended the job. In the observed run, no artifact of that job existed.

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

**3. Stop the runner.** Stops the daemon. Running jobs are handled as in item 5. actr then tries to report a cancelled job to GitHub as cancelled, and its cleanup steps and post hooks can still run. Read from code; not tried.

```
actr runner stop
```

`actr runner stop` does the same. Single runner: the running step is killed at once. Multi-repo: a foreground daemon gives running jobs 30 s first. Do not count on these 30 s with the service: the systemd unit keeps the default `KillMode=control-group`, which signals the steps together with the daemon, and launchd kills the daemon after a time of its own. Not tested. For a foreground daemon, find its PID and send SIGTERM:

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

- A cancel depends on lease renewal, not on messages. Delay: up to 50 s, or 150 s for HTTP 401, plus the call time.
- actr does not kill processes that are outside the running step's group, or that were left by an earlier step (exception: Linux cgroup limits, item 6).
- After a cancel, each cleanup step can run for up to 5 minutes. Post hooks share 5 minutes.
- Not checked: what the OS service manager does to child processes when the service stops.
