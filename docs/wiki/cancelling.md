Checked against v0.5.0.

# Cancelling a job

## Short answer

- Pressing Cancel at GitHub stops the running step late, after about five to six minutes. Until then the step keeps running. That is not a hang.
- GitHub sends its runners a `JobCancellation` message, and actr does not handle it: with all slots in use it does not poll, and with a free slot it skips the message.
- actr notices a cancel only when a lease renewal fails. [GitHub ends a cancelled job by force after five minutes](https://docs.github.com/en/actions/reference/workflows-and-actions/workflow-cancellation), and actr renews every 50 seconds, so the next renewal after that fails.
- When actr acts, it sends SIGKILL to the running step's process group. Processes outside that group are not killed.

## What the code does

1. **No broker messages during a job.** The poll loops (`RepoWorker.runLoop` in `internal/supervisor/worker.go`, and the loop in `cmd/actr/run.go`) poll only when no job holds their slot. A message that is not a job request (`RunnerJobRequest` or `PipelineAgentJobRequest`) is skipped. It is not acknowledged, and no job is stopped. No code maps a broker message to a cancel. GitHub's own runner does (`Runner.cs` in `actions/runner`).

2. **Lease renewal is the only cancel path.** `startLeaseRenewal` in `internal/engine/coordinator.go` starts from `ExecuteJob` after the workspace is ready, and stops when `ExecuteJob` returns.
   - Interval: 50 s, set as the default in `NewCoordinator`. No non-test code calls `WithRenewInterval`.
   - Each tick calls `RunServiceClient.RenewJob` (`internal/protocol/runservice.go`) with a 30 s timeout.
   - `IsJobCancelledOrGoneError` (`internal/protocol/broker.go`) is true for HTTP 404, 409 or 410, or for an error text that contains "cancelled", "canceled" or "expired". Execution is cancelled on the first such error.
   - `IsUnauthorizedError` (HTTP 401): execution is cancelled after three unauthorized answers in a row. A successful renewal resets the count.
   - Any other error (5xx, timeout, network) is ignored and resets the count. Renewal keeps going.
   - Delay: a cancel takes effect up to 50 s after the server starts answering with a matching error, plus the time of that call.
   - When it cancels, it adds `::warning::Job lease lost or cancelled on server` to the monitor's step log (`NotifyJobStepLog`). That line shows in `actr monitor` and the web view. It is not written to `daemon.log`.

3. **The cancel reaches the running step.** `cancelExec` cancels the job context, and the running step uses that context. On the host driver (`internal/driver/host/host.go`), `cmd.Cancel` calls `killProcessGroup` (`proc_unix.go`), which sends SIGKILL to `-pid`. The step shell is started with `Setpgid`, so its whole group dies at once. `cmd.WaitDelay` is 5 s.

4. **After a cancel only cleanup runs.** `executeJobStep` sets `jobCancelled`. A step runs only if its condition is `always()` or `cancelled()` (`shouldExecuteStep` in `internal/engine/expression.go`). Those steps and the post hooks run on `context.WithoutCancel` with a 5-minute limit each (`internal/engine/coordinator.go`). The cancel does not stop them. A repo `limits.timeout` cancels the job through the same kill path.

5. **Daemon shutdown (SIGTERM or Ctrl-C).**
   - Single-tenant: `cmd/actr/main.go` ties SIGINT and SIGTERM to the command context, and the job context comes from it. The running step's group is killed at once.
   - Multi-repo: `Supervisor.Start` (`internal/supervisor/supervisor.go`) stops polling, gives running jobs 30 s to finish, then cancels the job context and waits up to 3 s for workers to wind down.

6. **What is not killed.**
   - Processes left behind by a step that has already ended. After the step shell exits, the host driver does not kill its group. The kill in item 3 applies only to the step whose context was cancelled. `CleanupJob` on the host driver only clears limits.
   - Processes that moved to another process group (`setsid`, `setpgid`) during the running step.
   - Docker steps: `CleanupJob` in `internal/driver/docker/docker.go` force-removes the container at job end. How fast is not checked.

## Certain, and only reported

- Certain from code: items 1 to 6.
- Observed once on v0.5.0: a job ended as cancelled four to five minutes after Cancel, and its later steps were skipped. This fits the five minutes at GitHub plus the next renewal.
- Not checked: whether `always()` steps can still upload anything. They start only after GitHub has already ended the job. In the observed run, no artifact of that job existed.

## How to stop a job on the machine

These commands act on this machine only. They do not change what GitHub shows.

**1. Find the step shells.**

```
ps -axo pid,ppid,pgid,etime,command | grep "[s]tep_"
```

A step shell is its own process group leader, so its PGID equals its PID.

**2. End one step.** Sends SIGKILL to that step's group. The step fails. Later steps that do not use `always()` are skipped.

```
kill -KILL -- -<PGID>
```

**3. Stop the runner.** Stops the daemon. Running jobs are handled as in item 5.

```
actr runner stop
```

`actr service stop` does the same. Single-tenant: the running step is killed at once. Multi-repo: after a 30 s drain. For a foreground daemon, find its PID and send SIGTERM:

```
ps -axo pid,command | grep "[a]ctr run "
kill -TERM <PID>
```

This repo does not show what launchd, systemd or runit do to child processes when the service stops. Check with step 4.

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

**5. Dashboard.** `actr web stop` stops only the web dashboard (PID in `<config-dir>/web.pid`). It does not touch the runner or its jobs.

## Known limits

- A cancel depends on lease renewal, not on messages. Delay: up to 50 s, plus the call time.
- actr does not kill processes that are outside the running step's group, or that were left by an earlier step.
- After a cancel, cleanup steps and post hooks run for up to 5 minutes each.
- Not checked: what the OS service manager does to child processes when the service stops.
