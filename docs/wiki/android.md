Checked against v0.5.0.

# actr on Android (Termux)

On Android, actr is an android/arm64 binary that runs inside Termux. Host steps start through Android's system linker. Services run under runit (`sv`). Docker is not checked on a device. CPU and memory limits are weak on this path. Some native npm packages do not load (see the last section).

File names are under `internal/` unless another path is given.

## What is different from macOS and Linux

- Build: android/arm64 only. The release uses the Android NDK (`.goreleaser.yaml` `actr-android`, `.github/workflows/publish.yml`).
- Runner labels: OS `Android`, arch `ARM64` (`platform/platform.go` `runnerOSFor`, `runnerArchFor`).
- Program start: programs in Termux go through `/system/bin/linker64` (`platform/termux_exec.go` `wrapTermuxExec`). Other OSes use a plain `exec`.
- Host environment: on Android, `LD_PRELOAD` is kept only when it is Termux's `libtermux-exec` in `$PREFIX/lib` (`isAllowedTermuxPreload`).
- Services: runit with `sv` (`service/runit_termux.go`), not launchd or systemd.
- Browser: `IsHeadless` is true, but registration can still open a URL with `termux-open-url` when that command exists (`platform/default_android.go`, `platform/termux_exec.go`).
- Why the linker is used: the code does not say. The commit `1155385` (PR #34) is titled "route Termux execve via linker64 and validate shebang interpreters". The reason was not checked.

## How a program starts

`platform.CommandContext` is the single entry point. On Android it calls `wrapTermuxExec`. A file is wrapped only when all three are true:

1. The file is inside Termux: `$PREFIX`, or `/data/data/com.termux`.
2. The file is executable.
3. It is an ELF binary, or a `#!` script whose interpreter is also inside Termux.

A binary runs as `linker64 <binary> <args>`. A script runs as `linker64 <interpreter> [shebang-argument] <script> <args>`. Script chains are followed up to 4 levels deep.

Calls that go through the wrapper:

- the `sh` that runs each host `run:` step (`driver/host/host.go` `ExecuteStep`)
- node actions (`action/runner.go` `ExecuteNodeAction`) and the `node --version` check (`action/node.go`)
- `sv` commands (`service/runit_termux.go` `termuxSVCommand`)

Calls that do not go through the wrapper: programs that a step's own script starts. They are children of `sh`, and actr never sees them.

## Shebang lines

| first line of the file | wrapped by actr? | why |
|---|---|---|
| `#!/bin/sh`, `#!/bin/bash` | yes, if `$PREFIX/bin/<name>` exists | `/bin/` and `/usr/bin/` are rewritten to `$PREFIX/bin/` only when that file exists (`rewriteTermuxBinPath`) |
| `#! /usr/bin/env bash` | yes, if `$PREFIX/bin/env` exists | test `TestWrapTermuxExec_ShebangWithArgAndCRLF` |
| `#!/usr/bin/env node`, with no `$PREFIX/bin/env` | no | not rewritten, so the plain `exec` runs |
| `#!/system/bin/sh` | no | the interpreter is outside Termux (test `TestWrapTermuxExec_OutsidePrefixUnwrapped`) |
| shebang inside a `run:` step body | not used | actr writes the body to a file and runs `sh <file>`, so the first line is ignored |

actr never edits a file. The rewrite happens only at run time, and only for the top-level programs listed above.

Reported, not checked here: a script whose first line is `/usr/bin/env` fails when a step starts it, and it needs `termux-fix-shebang`. That tool is not in the actr code. Run it in an earlier step, once per file:

```sh
termux-fix-shebang node_modules/.bin/eslint
```

Files that a step starts by name (for example `./tool.js`) are children of `sh`, so actr does not wrap them.

## Services

- `actr service install` writes `run` into `$SVDIR/actr-runner`, or `$PREFIX/var/service/actr-runner` (`service/service_android.go` `Install`, `runit_termux.go` `termuxInstallService`). It needs `SVDIR` or `PREFIX`, or it fails.
- The run script calls `termux-wake-lock` if that command exists, then runs `exec actr run --config-dir <dir> 2>&1` (`GenerateTermuxRunnerRunScript`).
- `actr web install` does the same for `actr-web` (`InstallWeb`).
- `actr service install --headless` sets up both, see [headless.md](headless.md). The runner service is installed only after the runner is registered. A start after a reboot needs the Termux:Boot app.
- `start`, `stop` and `status` run `sv up`, `sv down` and `sv status` with `SVDIR` set (`termuxSVCommand`).
- `install.sh` does not restart services. It prints the `sv restart` command for each service it finds.
- Not checked on a device: that the runit services start and stay up.

```sh
actr service install
actr service start
actr service status
```

## Logs

- Service output goes through `svlogd -tt` into `$PREFIX/var/log/sv/<service>/` (`resolveTermuxLogDir`, `GenerateTermuxLogRunScript`). The log service exists only when `PREFIX` was set at install time.
- actr's own logs go to stderr (`logger/logger.go`). The run script sends stderr to `svlogd`.
- The job history database is `history.db` in the config directory (`cmd/actr/monitor.go`). The config directory is `ACTR_CONFIG_DIR`, then `ACT_RUNNER_CONFIG_DIR`, then `~/.actr` (`config/config.go`). Whether every run writes to it was not checked.

## Docker

- The Docker driver has no build tag, so it is built for Android too.
- Single runner: a job with `container:` uses it. `--driver docker` sends every job to it, so each job then needs a container image (`cmd/actr/run.go`, `driver/docker/docker.go` `PrepareJob`). Detection is in `cmd/actr/di.go` `DetectDockerDriver`.
- Multi-repo: set `driver: docker` for the repository (`supervisor/worker.go` `NewRepoWorker`). Then each of its jobs needs a container image. Without the setting, `container:` jobs fail.
- It needs a reachable Docker daemon.
- Not checked on a device: whether Termux can run a Docker daemon.
- Without one, a `container:` job fails with "Docker driver is not enabled/available" (`engine/coordinator.go` `resolveDriver`).

What to do: run jobs without `container:` on Android. Run container jobs on a Linux or macOS runner.

## CPU and memory limits

Set them under `limits:` in the runner config, in multi-repo mode under `repos.<alias>.limits`: `cpu`, `memory`, `pids`, `timeout` (`config/config.go`).

- Go sets the `linux` build tag for `android` too. So `driver/host/limits_linux.go` is the limiter that is built here. `limits_other.go` is not.
- First try: write cgroup v2 limits under `/sys/fs/cgroup/actr` (`tryCgroupsV2`). This needs that directory to be writable. Not checked on Termux.
- Fallback (`applyWatchdog`):
  - CPU: only lowers the priority (nice 10). It is not a cap.
  - Memory: every 100 ms, the watchdog reads the RSS of the process tree (`processWatchdog.run`). Above the limit, it sends SIGKILL to the step's process group, or to the step shell if that fails. Processes in other groups can survive. If it cannot read the step shell's memory, it stops watching for the rest of the step.
  - Pids: not enforced.
- `limits: timeout:` cancels the whole job (`engine/coordinator.go` `ExecuteJob`).

```yaml
# runner config
limits:
  memory: 2GiB
  timeout: 2h
```

Memory units are in `config/limits.go` (`ParseMemory`). The timeout uses Go's `time.ParseDuration` (`config/config.go`).

## Install

`install.sh` detects Termux from `TERMUX_VERSION`, or from `uname -o` = `Android`. It accepts arm64 only. It installs the binary to `$PREFIX/bin` when that folder is writable.

## Known limit (Observed)

Observed: some native npm packages built for android-arm64 do not load. Example: `unrs-resolver`, which an ESLint plugin uses, fails with `cannot locate symbol "__emutls_get_address"`.

The failure is in the package's native library. actr's code does not cause it. Not checked: which package versions are affected.

What to do:

1. Run the job that needs that plugin on a Linux or macOS runner. Give the job a `runs-on` with those labels.
2. If the Android job must run ESLint, drop the plugin from that job and keep it in the other job.
3. Or pin a plugin version that does not load that native package. Not checked whether one exists.
