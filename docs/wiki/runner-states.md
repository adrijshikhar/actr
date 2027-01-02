Checked against v0.5.0. Polling and cancel were checked against the code after it.

# Runner states: what GitHub shows and what actr does

## Short answer

- actr keeps polling while a job runs. It sends the status `Busy` while it has no free slot, and `Online` otherwise.
- GitHub learns that a runner is alive only from these polls.
- While an update or a clean-up holds the daemon back, only a running job is polled for.

## When actr polls, and with which status

Two run modes exist. A `config.yaml` or `config.yml` with `version: "1"` and a non-empty `repos:` map means multi-repo mode. Otherwise, the runner is in single-runner mode. Both modes use `PollMessage` (`internal/protocol/poll.go`). When a change of the free slots changes the status, it ends the open poll and the loop starts a new one with the new status, as GitHub's own runner does.

**Multi-repo mode** (`RepoWorker.runLoop` in `internal/supervisor/worker.go`). Each repo has its own worker and its own broker session. A slot is free when the repo is below its `max_concurrent_jobs` (default 1) and all repos together are below `global.max_concurrent_jobs` (default 2).

**Single-runner mode** (`runJobLoop` in `cmd/actr/run_loop.go`). There is one slot.

| Situation | Status of the polls |
|---|---|
| A slot is free | `Online` |
| The repo's slots are all in use | `Busy` |
| The global limit is full | `Busy`, also for idle repos |
| Hold, and this repo has a running job | `Busy` |
| Hold, and this repo has no running job | no poll |
| The daemon is stopping and waits for jobs | no poll |

A hold does not end a poll that is already open.

GitHub should send no job to a `Busy` runner. If one arrives anyway, it waits for a slot, and actr does not acknowledge it before it has one. With `--once`, actr ignores it.

## How to tell a busy runner from a dead one

A running daemon with a step shell under it is busy. Do not stop it unless you mean to cancel the job.

**1. Service state.** Same answer on all systems:

```
actr runner status
```

`actr runner status` does the same. Output `Service status: running` means the OS service manager runs the daemon. `installed/stopped` means it is not running. `not installed` means there is no service.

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

Use the config dir that was given at install. The default is `~/.actr`. In single-runner mode the log shows `received job request message` and `acquired job`. Multi-repo mode writes no job-start line, so use step 3 there.

## Decision table

| Service | Daemon process | Step shell | Meaning | What to do |
|---|---|---|---|---|
| running | yes | yes | Busy. | Leave it alone. |
| running | yes | no | Idle, waiting for a slot, or running a step with no host shell (a Node action or a Docker step). | Check `actr monitor` for an active step. If there is none and it stays offline, read the log. |
| running | no | n/a | Service says running, daemon is gone. | Read the log. Linux unit has `Restart=always` with `RestartSec=5`, and the macOS plist has `KeepAlive`, so the service manager restarts it. If it keeps dying, the log has the reason. |
| installed/stopped | no | n/a | Not running. | `actr runner start` |
| not installed | no | n/a | No service. | Install it: `actr runner install`. |

A runner that is offline at GitHub while the service runs and the daemon is alive is not a crash.

## Known limits

- While the daemon stops and waits for running jobs, it does not poll. GitHub may show it as offline then.
- The time GitHub waits before it shows offline is not known.
