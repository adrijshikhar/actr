Checked against v0.5.0.

# Logs: where output lives and what GitHub gets

## Short answer

- actr does not upload step logs to GitHub. The run service calls in the code are acquire, renew and complete. Complete sends the conclusion, outputs and step results, not logs. The reported `BlobNotFound` on the log download fits this. Reported by users, not checked here.
- Step output stays on the machine, in the daemon log and in the run history database.
- actr masks known secret values before it writes a step line. The mask has limits (see Secrets).

## Where things are

| What | macOS | Linux | Termux |
|---|---|---|---|
| Daemon log, including step output | `~/.actr/daemon.log` | `~/.actr/daemon.log` | `$PREFIX/var/log/sv/actr-runner/` (written by svlogd) |
| Run history (`runs`, `steps`, `step_logs`) | `~/.actr/history.db` | `~/.actr/history.db` | `~/.actr/history.db` |
| Live view | `actr monitor` | `actr monitor` | `actr monitor` |
| Web dashboard | `actr web` | `actr web` | `actr web` |

- The default config dir is `~/.actr`. `ACTR_CONFIG_DIR` changes it, and so does a `config.yaml` in the current folder ([the order](what-and-why.md#the-folder-actr)). The service log path is the config dir given at install, with `daemon.log` inside it (`internal/service/service.go`).
- The daemon writes step output to its stdout. launchd and systemd send stdout and stderr to `daemon.log`. Termux runs the daemon with `2>&1` under runit, so svlogd writes it.
- `history.db` is SQLite. The path is `<config-dir>/history.db`, or `<dir>/history.db` with `--runs-dir <dir>`, or the file itself with `--runs-dir <file>.db` (`resolveHistoryDBPath` in `cmd/actr/run.go`).
- The web dashboard listens on port 18490 by default (`service.DefaultWebPort`). `port` in `web.yaml` or `--port` changes it.
- `<config-dir>/runs` is not used for new runs. Startup only removes legacy JSON run folders there (`purgeLegacyJSONRuns`). Current logs are not in `~/.actr/runs`.

## How to read logs

1. **While a job runs:** `actr monitor`. Step lines appear as they are produced. Needs the daemon running.
2. **Daemon log:** `tail -n 200 ~/.actr/daemon.log` on macOS and Linux. On Termux, run `ls "$PREFIX/var/log/sv/actr-runner/"` and read the newest file.
3. **After a job:** open the run in `actr web`. Or read the history database with the `sqlite3` command, if it is installed:

   ```
   sqlite3 ~/.actr/history.db "SELECT id, name, status, started_at FROM runs ORDER BY started_at DESC LIMIT 10;"
   sqlite3 ~/.actr/history.db "SELECT id, name, status FROM steps WHERE run_id = '<run-id>' ORDER BY step_index;"
   sqlite3 ~/.actr/history.db "SELECT log_line FROM step_logs WHERE run_id = '<run-id>' AND step_id = '<step-id>' ORDER BY line_num;"
   ```

4. **Keep your own copy:** add `> step.log` to the last command above. The export is masked, as the stored lines are. Export before the run is pruned.

   Do not copy tool output to a file inside a step, for example with `tee`. That file is not masked, and `tool | tee file` under `sh` reports success when the tool fails.

**Artifact upload is not recommended.** actr has no artifact code. It passes `ACTIONS_RUNTIME_URL` and `ACTIONS_RESULTS_URL` into steps. Whether a third-party upload step works in v0.5.0 was not checked.

## How long things are kept

- **Runs:** the newest 50 runs by default (`retention.max_runs`). Completed runs are also removed, oldest first, while the total log size is above 200 MB in single-runner mode or 500 MB in multi-repo mode (`retention.max_disk_mb`). Pruning runs when a run finishes (`internal/monitor/server.go`, `Prune`). Removing a run also removes its steps and log lines (foreign keys with `ON DELETE CASCADE`).
- **Telemetry rows** (the vitals samples): 250,000 rows and 30 days by default (`retention.max_telemetry_rows`, `retention.max_telemetry_days`; `cmd/actr/pprof.go`).
- **Set the limits** in the runner config (`retention:`). In multi-repo mode, put it under `global:`.
- **`daemon.log`:** not rotated by default. Set `retention.max_daemon_log_mb` (default 0 = off; newer than v0.5.0) at the top level, or under `global:` when the file has `repos:`. The daemon looks after each job and every 5 minutes. When the log is larger than this, it copies the newest part, as much as the limit, to `daemon.log.1` and empties the log. Older lines are gone. It keeps one old file only.
- **Termux:** svlogd writes the log there, and actr does not touch it. The run script sets no size limit, so svlogd's own defaults apply. Not checked here.

## Secrets

- These values are masked in step output: the job token, the runtime token (`ACTIONS_RUNTIME_TOKEN`), the control token, the job's secrets, values from the actr vault, and values that a step registers with `::add-mask::`. Masking happens before a line is printed, sent to the monitor, or stored (`buildJobMasker` in `internal/engine/coordinator.go`, `SecretMasker` in `internal/engine/step_logger.go`).
- Masking works on the known values only. The code does no pattern matching, so a secret the job did not register is not masked. Read from the code; not tested.
- Each line of a secret is trimmed. A line shorter than 3 bytes is not masked.
- One job holds at most 10,000 mask values. Values added after that are not masked.
- A step output (`GITHUB_OUTPUT` value) that contains a masked secret is not sent to GitHub as a job output. Later steps in the same job can still read it. A notice goes to the step log.

## Known limits

- No step logs reach GitHub for actr jobs.
- Lines written to `daemon.log` while actr copies it for rotation can be lost.
- Masking depends on the known values list above.
- The cancel warning from lease renewal can show live in the web run view only. `actr monitor`, `history.db` and `daemon.log` do not have it.
