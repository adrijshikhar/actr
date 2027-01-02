Checked against v0.5.0.

# What actr is, why it is built this way, and its parts

[Back to the wiki start](README.md) · [How a job flows](life-of-a-job.md)

## What actr is

actr is one binary, `actr`. It registers a machine with a GitHub repository or organization. A background process then keeps a session open with GitHub's broker, takes the jobs that GitHub sends to it, runs their steps on the machine, and reports the result. It also keeps a local history of every run.

## What actr is not

- **Not a GitHub-hosted runner.** GitHub decides which jobs reach actr, using the `runs-on` labels. actr only takes what GitHub sends it.
- **Not a container runner by default.** Steps run as host processes. A job uses Docker only when it names a `container:` image, or when the runner is set to the docker driver (`resolveDriver` in `internal/engine/coordinator.go`). The docker driver needs a `container:` image in either case. In multi-repo mode, the repository also needs `driver: docker`.
- **Not a log store at GitHub.** Step output goes to the local history database. No code path in the repository uploads step logs.
- **Not a runner for every action.** Only actions with a `node` runtime run. Other action types fail the step with "unsupported action runner" (`executeActionStep`).
- **Not a sandbox.** Steps run as the user that started the daemon. Resource limits are optional (see `limits` in [life-of-a-job.md](life-of-a-job.md#known-limits)).

## Why it is built this way

These points come from [PRINCIPLES.md](../../PRINCIPLES.md). Each one was checked against the code.

- **One static binary.** The darwin and linux release builds set `CGO_ENABLED=0` (`.goreleaser.yaml`). The history database uses the pure-Go driver `modernc.org/sqlite`. The Android build sets `CGO_ENABLED=1`.
- **Host first.** A simple step starts a process with `os/exec` on the host (`ExecuteStep` in `internal/driver/host/host.go`). Docker is not needed for that.
- **The daemon runs alone; the monitor attaches.** The daemon takes jobs. Monitors and the web dashboard connect to a Unix socket, `daemon.sock`. Closing a monitor does not touch a job.
- **Runner files stay out of the workspace.** The host driver writes each step script into the job's `RUNNER_TEMP` folder and deletes it after the step (`ExecuteStep`).
- **Secrets stay on the machine.** A vault fills only variables that are empty in the step's environment, job-level ones included. It injects nothing for fork pull requests and other untrusted events, though it still looks the name up (`prepareStepEnvironment`, `isTrustedContext`). Secret values are masked in logs.
- **Unattended recovery.** The client refreshes its OAuth token when it expires and after one HTTP 401 (`maybeRefreshExpiredToken`, `refreshIfNeeded`). It creates a new session when the old one is gone (`CreateSession`). The poll loop backs off after errors (`runLoop`). Runs still marked `running` or `queued` when the daemon starts again are marked `interrupted` (`RecoverInterruptedRuns`).

## The parts

Folders are under the repository root.

| Part | Folder | What it does | How it talks to others |
|---|---|---|---|
| CLI | `cmd/actr` | Commands: `register`, `run`, `service`, `runner`, `web`, `keys`, `monitor`, `secrets`, `doctor`, `completion`. | Writes the config folder. Installs the OS service. Attaches to `daemon.sock`. |
| Daemon | `cmd/actr/run.go` (`actr run`) | Takes `daemon.lock`, reads the config, starts history and monitor, opens the broker session, polls. Runs in the foreground. The OS service runs it. | Calls GitHub over HTTPS. Serves `daemon.sock`. Writes `history.db`. |
| Supervisor and workers | `internal/supervisor` | Multi-repo mode. One `RepoWorker` per repository. `ResourceManager` caps jobs across all repositories. Reloads on SIGHUP or `POST /reload`. | Each worker has its own broker session and run-service client. |
| Broker client | `internal/protocol/broker.go`, `token.go` | Session, polling, acknowledging, OAuth assertion, decrypting messages. | HTTPS to the broker URL in `.runner`. The OAuth URL is in `.credentials`. |
| Run-service client | `internal/protocol/runservice.go` | Acquires a job, renews its lease, reports completion. Parses GitHub's job JSON. | HTTPS to the run-service URL from the job message. |
| Registration | `cmd/actr/register.go`, `internal/protocol/register.go`, `internal/registration` | Gets a token (`gh api` or `--token`), makes an RSA key, registers the agent, writes the config files. | GitHub API through `gh`, then the agent pool API. |
| Engine | `internal/engine` | Runs one job: workspace, environment, steps, conditions, command files, post-step hooks, lease renewal. | Drivers, action resolver, vault, monitor, run-service client. |
| Host and docker drivers | `internal/driver/host`, `internal/driver/docker` | Run one step: a process group on the host, or a container. | OS process API, or the Docker Engine API. |
| Action engine | `internal/action` | Downloads a node action, caches it, finds a Node binary, runs the action's main file. | HTTPS to `codeload.github.com`. A local Node binary. |
| Secret vault | `internal/vault` | Providers: macOS Keychain (through `/usr/bin/security`), an encrypted file, HashiCorp Vault KV v2, AWS Secrets Manager. Several providers can be chained. | The local keychain or file. HashiCorp and AWS endpoints from `config.yaml`. |
| Run history | `internal/history` | SQLite store with tables `runs`, `steps`, `step_logs`, `telemetry_samples`. Crash recovery and pruning. | Written by the daemon through the monitor's persist queue, and by crash recovery at start. Read by monitor and web. |
| Monitor | `internal/monitor`, `internal/tui`, `cmd/actr/monitor.go` | Daemon side: in-memory state and the socket server. Terminal UI: the client. | Unix socket `daemon.sock`. Reads `history.db` when the daemon is down. |
| Web dashboard | `internal/web`, `internal/webauth`, `cmd/actr/web.go` | HTTP API and embedded UI. Login with [access keys](remote.md#keys-and-roles). | Browser over HTTP. Reads `daemon.sock` and `history.db`. Default `127.0.0.1:18490`. |
| Platform layer | `internal/platform`, `internal/service`, `internal/power` | Differences between OSes: environment for child processes, Termux exec wrapping, launchd, systemd and runit units, a sleep lock during jobs. | `launchctl`, `systemctl`, `sv`, `/usr/bin/caffeinate`. |
| Telemetry | `internal/telemetry`, `internal/monitor/telemetry.go`, `internal/monitor/host_vitals.go` | Exports traces and metrics over OTLP (`--otel-endpoint`). Samples step and host CPU and memory. | OTLP collector over HTTP or gRPC. |
| Config | `internal/config` | Reads and writes `.runner`, `.credentials`, `config.yaml` and the multi-repo file. | Files only. |

### How the parts talk

- **Daemon and GitHub (HTTPS).** Broker: `POST /session`, `GET /message`, `POST /acknowledge`, `DELETE /session`. Run service: `POST /acquirejob`, `/renewjob`, `/completejob`. Every URL is checked first (`validateRemoteURL`).
- **Daemon and clients (Unix socket).** `daemon.sock`, mode `0600`. Routes: `GET /snapshot`, `GET /stream` (newline-delimited JSON, not SSE), `GET /runs/{runID}/steps/{stepID}/logs`, `POST /reload`.
- **Daemon and history.** In-process. The monitor's persist queue writes rows and batched step log lines (`internal/monitor/persist_queue.go`).
- **Web and monitor and history.** They open `history.db` directly when the daemon is not running.
- **OS service and daemon.** launchd and systemd run `actr run --config-dir <folder>`. launchd uses `KeepAlive`. systemd uses `Restart=always`.

## The folder `~/.actr`

The default folder is `~/.actr`. actr takes the first of these: `--config-dir`, `ACTR_CONFIG_DIR`, `ACT_RUNNER_CONFIG_DIR`, the current folder if it holds `.runner`, `config.yaml` or `config.yml`, and then `~/.actr` (`resolveConfigDir` in `cmd/actr/run.go`). So inside a project that has its own `config.yaml`, pass `--config-dir ~/.actr`. Otherwise `actr monitor` shows OFFLINE, and on Linux and Termux `actr secrets set` writes its vault files into that project. In multi-repo mode each repository has its own folder, `repos/<alias>/`, with the same runner files.

| File or folder | Written by | What it is for |
|---|---|---|
| `.runner` | `register` | Agent id and name, pool id, broker URL, work folder. Mode `0600`. |
| `.credentials` | `register` | OAuth client id, auth URL and ID token. Mode `0600`. |
| `.credentials_rsaparams` | `register` | RSA key parameters. Signs the OAuth assertion. |
| `.session` | broker client | Id of the current broker session. Lets a stale session be deleted after HTTP 409. |
| `config.yaml` (or `.yml`) | you | Optional. Single runner: `runner`, `limits`, `driver`, `retention`, `cache`, `vault`, `global.web` (only while there is no `web.yaml`). Multi-repo: a file with `version: "1"` and a non-empty `repos:` map. |
| `web.yaml` | `actr web install`, or you | [Web settings](remote.md#webyaml). |
| `auth.json`, `auth.lock` | `actr keys`, web dashboard | Fingerprints of access keys and logins, and the lock for changes. |
| `repos/<alias>/` | `register --repo-alias` or multi-repo setup | Runner files for one repository. |
| `daemon.lock` | `actr run` | Held while the daemon runs. A second daemon in the same folder refuses to start. |
| `daemon.sock` | daemon | Socket for monitor and web. Removed when the monitor server stops. |
| `daemon.log` | OS service definition | Standard output and error of the service. |
| `daemon.log.1` | daemon | The old log, when `retention.max_daemon_log_mb` is set ([logs](logs.md)). |
| `history.db` | daemon, monitor, web | Run history (SQLite). |
| `vault.enc` | file vault | Encrypted secrets. Used on non-macOS systems by default. |
| `vault.key` | file vault | Key file, used when `ACTR_VAULT_PASSPHRASE` is not set. Keep it private. |
| `vault.migrate.lock` | vault factory | Short lock held while the vault key is migrated. |
| `_work/` | daemon | Job work folder. Holds `_temp/<job>`, `_tool` (tool cache), `_actions/<owner>/<repo>/<version>` (downloaded actions), and one folder per job. |
| `_cache/` | daemon | Own Go, npm and pnpm caches of the jobs, when switched on ([build caches](build-caches.md)). |
| `web.pid`, `web.log` | `actr web` (background mode) | Process id and log of the background dashboard. |
| `runs/` | old versions | JSON run files from older versions. `actr run` deletes them when it finds them. |

`_work` is the default work folder. A single runner resolves a relative value against the folder the process starts in. The OS service sets that folder to the config folder. A manual `actr run` from elsewhere puts `_work` in the current folder. In multi-repo mode, a relative value resolves against `repos/<alias>/`, and an absolute path is used as is.
