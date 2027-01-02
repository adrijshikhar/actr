Checked against v0.5.0.

# Runner states: what GitHub shows and what actr does

## Short answer

- GitHub may show a runner as **offline** while a job runs. That alone is not a crash.
- GitHub learns that a runner is alive only from actr's broker polls. Every poll sends status `Online`. actr never sends a busy status. `GetMessage` and `AcknowledgeMessage` in `internal/protocol/broker.go` both set `status=Online`, and no other status string exists in `internal/protocol`.
- actr does not poll while it has no free slot. A running job can hold the last slot, so the runner goes silent for the whole job.

## When polling stops

Two run modes exist. A `config.yaml` or `config.yml` with `version: "1"` and a non-empty `repos:` map means multi-repo mode. Otherwise, the runner is in single-runner mode.

**Multi-repo mode** (`RepoWorker.runLoop` in `internal/supervisor/worker.go`). Each repo has its own worker and its own broker session. One loop pass does this, in order:

1. Take a slot from the repo's semaphore. Size: the repo's `max_concurrent_jobs` (default 1).
2. Wait in `ResourceManager.WaitAvailable` (`internal/supervisor/resource.go`) until the global count is below `global.max_concurrent_jobs` (default 2).
3. Call `GetMessage`. This is the only poll.

The repo slot from step 1 is released only when the job goroutine ends. So:

| Situation | Polls? | What GitHub sees |
|---|---|---|
| Repo max 1, one job running | No | may show offline during the job |
| Repo max 2, one job running | Yes, one slot is free | online |
| Repo max 2, two jobs running | No | may show offline |
| Global limit full (any repo) | No, the loop waits at step 2 | may show offline, including idle repos |
| Message received, global permit full | No, the loop waits in `resMgr.Acquire` before it acknowledges | may show offline |

Each repo has its own runner session. A busy repo can look offline while another repo still shows online.

**Single-runner mode** (the loop in `cmd/actr/run.go`, which calls `executeSingleTenantJob`). The job runs inside the loop, so there is no poll while a job runs. This is so whatever the limits. GitHub may show the runner as offline during the job.

GitHub's own runner does this differently: it keeps polling during a job and sends the status `Busy` (`BrokerMessageListener.cs` in `actions/runner`). How long GitHub waits before it shows a silent runner as offline is not documented here.

## How to tell a busy runner from a dead one

A running daemon with a step shell under it is busy. GitHub may show it as offline during that time. Do not stop it unless you mean to cancel the job.

**1. Service state.** Same answer on all systems:

```
actr runner status
```

`actr service status` does the same. Output `Service status: running` means the OS service manager runs the daemon. `installed/stopped` means it is not running. `not installed` means there is no service.

Native checks, if you want the raw answer:

- macOS (launchd label `com.github.actr`, plist in `~/Library/LaunchAgents/`): `launchctl list com.github.actr`. A `"PID" =` line means running.
- Linux (user unit `actr.service`): `systemctl --user is-active actr.service`
- Termux (runit service `actr-runner`): `SVDIR="$PREFIX/var/service" sv status actr-runner`. `run:` means running, `down:` means stopped.

**2. Daemon process and step shells.**

```
ps -axo pid,ppid,pgid,etime,command | grep "[a]ctr run "
ps -axo pid,ppid,pgid,etime,command | grep "[s]tep_"
```

- A `actr run` line: the daemon is alive. Its children are the step shells.
- A `step_<id>_*.sh` line: a step is running. The name pattern comes from `internal/driver/host/host.go`.

**3. Live view.**

```
actr monitor
actr monitor --config-dir ~/.actr
```

- `● ACTIVE` in the RUN VITALS box: a step is running.
- `● IDLE` with `DAEMON: ● CONNECTED (LIVE)`: the daemon is alive, and no step is being measured.
- `◉ OFFLINE (HISTORY)` with "Daemon offline, polling for connection...": the socket `<config-dir>/daemon.sock` cannot be reached. Wrong config dir, or no daemon. These strings are in `internal/tui/telemetry.go`.

**4. Daemon log.** Step output is in this log too.

- macOS and Linux: `tail -n 200 ~/.actr/daemon.log`
- Termux: `ls "$PREFIX/var/log/sv/actr-runner/"`, then read the newest file in that folder.

Use the config dir that was given at install. The default is `~/.actr`. A `config.yaml` in the current folder changes it ([the order](what-and-why.md#the-folder-actr)). In single-runner mode the log shows `received job request message` and `acquired job`. Multi-repo mode writes no job-start line, so use step 3 there.

## Decision table

| Service | Daemon process | Step shell | Meaning | What to do |
|---|---|---|---|---|
| running | yes | yes | Busy. GitHub may show it as offline. | Leave it alone. |
| running | yes | no | Idle, waiting for a slot, or running a step with no host shell (a Node action or a Docker step). | Check `actr monitor` for an active step. If there is none and it stays offline, read the log. |
| running | no | n/a | Service says running, daemon is gone. | Read the log. Linux unit has `Restart=always` with `RestartSec=5`, and the macOS plist has `KeepAlive`, so the service manager restarts it. A single runner also exits by itself after a job that could not be prepared or reported ([why](life-of-a-job.md#13-report-the-result)). If it keeps dying, the log has the reason. |
| installed/stopped | no | n/a | Not running. | `actr runner start` |
| not installed | no | n/a | No service. | Install it: `actr runner install`. |

A runner that is offline at GitHub while the service runs and the daemon is alive is not a crash.

## Known limits

- actr sends no busy status. GitHub may show it as offline while a job runs.
- When all slots are in use, or the global limit is full, actr does not poll. Nothing is wrong in that case.
- The time GitHub waits before it shows offline is not known.
