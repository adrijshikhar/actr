Checked against v0.5.0. Polling and cancel were checked against the code after it.

# Life of a job

[Back to the wiki start](README.md) · [The parts and the config folder](what-and-why.md)

Each step gives what happens, why, the function that does it, what you can see from outside, and what happens on failure. Paths are relative to the repository root.

## How many jobs run at the same time

There are two modes. Which one runs depends on `config.yaml` or `config.yml`.

- **Single runner** (`actr run` with no multi-repo `config.yaml` or `config.yml`): one job at a time. The loop (`runJobLoop`, `cmd/actr/run_loop.go`) runs the job beside the polls.
- **Multi-repo** (`config.yaml` or `config.yml` with `version: "1"` and a non-empty `repos:` map): jobs run in parallel up to two limits.
  - `global.max_concurrent_jobs` caps all repositories together. Missing or `0` means 2 (`LoadSupervisorConfig`, `internal/config/multirepo.go`). Enforced by `ResourceManager` (`internal/supervisor/resource.go`).
  - `repos.<alias>.max_concurrent_jobs` caps one repository. Missing or `0` means 1. Enforced by `repoSem` in `RepoWorker` (`internal/supervisor/worker.go`).
  - A new job starts only when both limits have room. Lowering a limit does not stop running jobs.
- `actr register` in multi-repo mode writes global 2 when it creates the file, and repository 1 (`cmd/actr/register.go`).
- The global value can be changed without a restart: SIGHUP or `POST /reload` calls `Supervisor.Reload`, which resizes the limit.
- A reload also replaces the worker of a repository whose settings changed, and waits up to 30 s for its running jobs. A job that takes longer goes on. A cancel from GitHub still reaches it through the new worker, and a daemon shutdown still waits for it like for any other job.

## 1. Register

- **What:** `actr register --url <repo> [--token <t> | --token-stdin]`. Without a token, `FetchRegistrationTokenGH` (`internal/registration/token.go`) runs `gh api` on `/repos/<owner>/<repo>/actions/runners/registration-token`.
- **Why:** GitHub needs a runner identity that holds a public key.
- **Code:** `RegisterRunner` (`internal/protocol/register.go`). It posts to the registration URL with `Authorization: RemoteAuth <token>`. It then adds the agent to the pool with a new 2048-bit RSA public key (`GenerateRSAKeyPair`).
- **Outside:** the "Successfully registered runner" message. Files appear in the config folder (`.runner`, `.credentials`, `.credentials_rsaparams`).
- **On failure:** if `RegisterRunner` fails, no runner files are written. A later save error can leave some of them, such as `.runner`.

## 2. Start the daemon

- **What:** the OS service runs `actr run --config-dir <folder>`. Or you run it yourself.
- **Code:** `newRunCmd` (`cmd/actr/run.go`). Main steps: take `daemon.lock` (refuses a second daemon); load `config.yaml`; if it is multi-repo, build the supervisor (`NewSupervisor`) and start it; otherwise read `.runner`, `.credentials` and `.credentials_rsaparams`. `wireHistoryStore` opens `history.db` and marks leftover `running` and `queued` runs `interrupted`. `monitor.NewServer(...).Start()` opens `daemon.sock` with mode `0600`. Then `CreateSession`.
- **Outside:** `actr runner status`. The line "Listening for Jobs" (single runner). `daemon.log`.
- **On failure:** a held lock stops startup with "daemon is already running". A monitor socket that fails to start is a warning; the daemon runs without it. A failed session in single-runner mode exits with an error. The OS service restarts the process (launchd `KeepAlive`, systemd `Restart=always`).

## 3. Broker session

- **What:** the client first gets an OAuth token. It signs a PS256 JWT that expires in 240 seconds with the runner's RSA key, and sends it to the auth URL as a `client_credentials` grant (`acquireOAuthTokenWithExpiry`, `internal/protocol/token.go`). Then `POST <broker>/session` with the agent id, name and version `3.0.0`. The reply holds a session id and an AES key encrypted with the runner's RSA key.
- **Code:** `BrokerClient.CreateSession` (`internal/protocol/broker.go`). It writes the session id to `.session`.
- **Outside:** `.session`. Log "failed to create broker session".
- **On failure:** HTTP 401 refreshes the token once (`refreshIfNeeded`). HTTP 409 deletes the saved stale session and retries, up to 9 more times, with a wait that starts at 2 seconds, doubles, and stops at 10 seconds.

## 4. Polling

- **What:** `GET <broker>/message?sessionId=…&status=<Online or Busy>&runnerVersion=3.0.0&os=…&architecture=…&disableUpdate=false`. HTTP 200 carries a message. HTTP 202 or 204 means none.
- **Why:** GitHub holds a job until a runner asks for it.
- **Code:** `BrokerClient.GetMessage`, `fetchMessage` and `PollMessage` (`internal/protocol/poll.go`). The loops poll also while a job runs: `Busy` with no free slot, `Online` otherwise ([runner-states.md](runner-states.md)).
- **Other messages:** `JobCancellation` stops the named job ([cancelling.md](cancelling.md)). Anything else that is not `RunnerJobRequest` or `PipelineAgentJobRequest` is dropped. actr does not acknowledge them.
- **Outside:** supervisor mode logs only errors and warnings. Single runner logs "failed to get message" and "received job request message".
- **On failure:** worker: a poll error waits 0.5 s, then doubles up to 10 s. A successful poll resets the wait. Single runner: a fixed 1-second wait. A session-invalid error (HTTP 404 or 410, or text `RunnerSessionInvalid`) creates a new session.

## 5. Take the job

- **What:** the message body is JSON with `runner_request_id`, `run_service_url` and `billing_owner_id` (`JobRequestReference`). If the message has an IV, `fetchMessage` decrypts the body with the session key first.
- **Supervisor order:** the worker takes the repository's slot and a global permit at once, then acknowledges. The next poll says `Busy` if that was the last free slot. If a slot is not free, the job waits beside the poll loop, unacknowledged. A repeated message for it is ignored.
- **Ack:** `POST <broker>/acknowledge?sessionId=…&status=Online` with `runnerRequestId`.
- **Outside:** log "failed to ack message" (supervisor) or "failed to acknowledge message" (single runner).
- **On failure:** supervisor: an ack error ends the dispatch; the job is not run; no completion is sent. Single runner: an ack error is logged and the job runs anyway. The only retry: on HTTP 401, `AcknowledgeMessage` refreshes the token and tries once more.

## 6. Get the job's content

- **What:** `POST <run service>/acquirejob` with `jobMessageId` and `billingOwnerId`. The bearer token is the broker token.
- **Code:** `RunServiceClient.AcquireJob` → `postJSON` → `ParseAcquiredJob` (`internal/protocol/runservice.go`). The reply becomes a `JobSpecification`: plan id, job id and name, steps, variables, endpoints, container, job token.
- **Control token:** `ResolveControlToken` (`internal/engine/coordinator.go`) returns the job's own token when present, and the broker token otherwise. The step environment never receives the broker token.
- **Outside:** single runner logs "acquired job" with `jobId` and `jobName`. Supervisor logs nothing here.
- **On failure:** no completion is sent. Supervisor logs "failed to acquire job". Single runner with `--once` returns an error; otherwise it continues polling.

## 7. Prepare the workspace

- **Driver choice:** `resolveDriver` picks the docker driver when the job has a `container:`, and the default driver otherwise. The default is the host driver. It is docker if you set it (single runner: `--driver`, `ACTR_DRIVER` or `driver.default`; multi-repo: `driver: docker` on the repository). The docker driver needs a job with a `container:` image. In multi-repo mode, container jobs need `driver: docker`.
- **Code:** `ExecuteJob` → `prepareJobWorkspace` (`internal/engine/coordinator.go`). It creates `<work>/_temp/<job id>` (mode `0700`), `<work>/_tool` (or `RUNNER_TOOL_CACHE`), and `<work>/<job name>[-suffix]`. The job folder is deleted and recreated first. Then `hydrateJobEnvironment` sets the `RUNNER_*` and `GITHUB_*` values. Then the driver's `PrepareJob` runs.
- **Where `<work>` is:** the stored `WorkFolder`, `_work` by default. In multi-repo mode, a relative value resolves against the repository's config folder (normally `repos/<alias>`), and an absolute path is used as is. In single-runner mode, a relative value resolves against the process's current folder.
- **Outside:** the folder under `<work>/`.
- **On failure:** `ExecuteJob` returns a failure completion and an error. No step runs. `actr run --once` then ends with that error.

## 8. Lease renewal

- **What:** every 50 seconds, `POST <run service>/renewjob` with plan id and job id. Each call has a 30-second timeout.
- **Code:** `startLeaseRenewal` (`internal/engine/coordinator.go`). The interval comes from `renewInterval`, which defaults to 50 seconds. `WithRenewInterval` is never called in this repository, so 50 seconds always applies.
- **If the server says the job is gone or cancelled** (HTTP 404, 409 or 410, or text "cancelled", "canceled" or "expired"), the job context is cancelled. Running step processes get SIGKILL. Three HTTP 401 answers in a row also cancel the job.
- **Other renewal errors** are dropped silently.
- **Outside:** the running step is killed. The lease warning has no step id, so the monitor drops it (`applyStepLogLocked`).
- **Cancel at GitHub:** GitHub's cancel message stops the job. This renewal is the second way actr notices a cancel. See [cancelling.md](cancelling.md).

## 9. Resolve actions

- **When:** a step that uses `uses:` (`executeActionStep`, `internal/engine/coordinator.go`).
- **Download:** `ActionResolver.Resolve` (`internal/action/resolver.go`) fetches `https://codeload.github.com/<owner>/<repo>/tar.gz/<version>` once. The result goes to `<work>/_actions/<owner>/<repo>/<version>`. A lock file and a `.completed` marker guard it. Limits: 20,000 entries, 500 MB in total, 100 MB per file. Extraction refuses paths that leave the folder.
- **Node:** `HostNodeDetector.Detect` (`internal/action/node.go`) checks, in order: the configured path, `ACTR_NODE_PATH`, `PATH`, and then version-manager folders and standard locations.
- **Run:** `ExecuteNodeAction` (`internal/action/runner.go`) runs `node <main file>`. It sets `INPUT_*` variables in both hyphen and underscore forms, and sets `AGENT_TOOLSDIRECTORY`.
- **Not allowed:** Node actions inside container jobs. Actions that are not `node*` fail. `actions/checkout` is the exception: it is a built-in script and also runs in container jobs.
- **Outside:** resolve and parse errors appear in the step log.
- **On failure:** the step fails with the action's exit code, or 1.

## 10. Run the steps

`runJobSteps` → `executeJobStep`, in job order. For each step:

1. **Condition.** An empty `if:` runs the step only while nothing has failed (`shouldExecuteStep`, `internal/engine/expression.go`). An `if:` that calls `success()`, `failure()`, `always()` or `cancelled()` is honoured.
2. **Command files.** `createStepCommandFiles` makes `GITHUB_ENV`, `GITHUB_OUTPUT`, `GITHUB_PATH` and `GITHUB_STATE` files in `_temp`.
3. **Environment.** The cumulative job environment plus the step's own. An empty value is looked up in the vault (`prepareStepEnvironment`), for every event. Secrets are not injected for untrusted events. Trusted events are push, workflow_dispatch, same-repo pull requests and local runs. When a secret is found but the event is untrusted, a notice is logged. Found values are masked.
4. **Working directory.** On the host, it must be inside the job folder. It is created if missing.
5. **Run.** A script step goes through `executeStep` to the driver's `ExecuteStep`. On the host (`internal/driver/host/host.go`), the script is written to `RUNNER_TEMP` and run with `sh <file>` in its own process group. Output goes to the step logger, which forwards it to the monitor. Checkout steps are built into the engine (`isCheckoutStep`, `generateCheckoutScript`), and their script starts with `set -e`.
6. **Result.** Exit 0: the command files are read (`ingestStepCommandFiles`): `PATH`, env, outputs, state. Non-zero: the step fails, the job is marked failed, and later steps without `if:` are skipped.
7. **Background programs.** On the host, a `run:` or action step can leave a program running (`server &`). actr waits 5 s for the output to end, then ends the step with the script's exit code. The program goes on, and its later output is read but not logged. At the end of the job, after the post hooks, actr stops it if it still holds the step's output open and has not left the step's process group, for example with `setsid` (`internal/platform/background.go`). On Windows actr only closes the output.

- **Outside:** step log lines, the monitor tree (`actr monitor`, web), and `step_logs` rows in `history.db`.
- **On failure:** a step that cannot start (bad working directory, command file error) ends the job with a failure. A step that exits non-zero marks the job failed and the run continues with the steps that still match their conditions.

## 11. Post-step hooks

- **What:** an action can register a `post` script. These run after all steps, in reverse order of registration (`executePostHooks`). A script runs only if its `post-if` condition passes. The default is `always()`, which includes failed and cancelled jobs.
- **Context:** they get a fresh context from `context.WithoutCancel` with a 5-minute limit, and `STATE_*` values from `GITHUB_STATE`.
- **On failure:** a failing hook turns a successful job into a failed one.

## 12. Clean up

- **Order** (defers run last in, first out, in `ExecuteJob`): post-step hooks; stop lease renewal; the driver's `CleanupJob` (10-second timeout; the docker driver removes the container; the host driver clears limits); finish monitoring (run row, peak vitals); end the trace span. Then the caller reports the result (step 13). The lease is not renewed during cleanup.
- **Per step:** the command files and the script file are deleted.
- **Kept:** the job folder and `_temp/<job>`. Nothing removes them when the job ends. The next job with the same folder name deletes it first.
- **On failure:** cleanup errors are ignored.

## 13. Report the result

- **What:** `POST <run service>/completejob` with the plan id, job id, conclusion (`succeeded`, `failed` or `canceled`), outputs and per-step results (`CompleteJobRequest`, `NormalizeConclusion`).
- **Code:** `dispatchJob` (`internal/supervisor/worker.go`) and `executeSingleTenantJob` (`cmd/actr/run.go`), after `ExecuteJob` returns. The call uses the job token, or the broker token when the job has none (`ResolveControlToken`). It has a 15-second timeout and uses `context.WithoutCancel`. The response cap is 1 MB.
- **Outside:** single runner logs "failed to report job completion" on error.
- **On failure:** nothing retries. The supervisor discards the error (`_ = runClient.CompleteJob`) and goes on.
- **A single runner goes on after such an error** and takes the next job. Only `--once` ends with the error.

## 14. History

- **Code:** the engine's `publishJobStart` sends the job start to the monitor. The monitor's persist queue (`internal/monitor/persist_queue.go`) writes `StartRun`, `FinishStep`, batched `AppendStepLogs`, and `FinishRun`. After `FinishRun`, `Prune` removes the oldest finished runs (`internal/monitor/server.go`).
- **Limits:** 50 runs by default. Disk limit 200 MB for a single runner, 500 MB in multi-repo mode, unless `retention` sets it.
- **Outside:** `actr monitor` (offline mode reads `history.db`), the web dashboard, `history.db`.
- **On failure:** a write error is logged and the job goes on. If the daemon dies mid-run, the row stays `running` until the next daemon start marks it `interrupted`.

## Shutdown

- **Single runner:** SIGINT or SIGTERM cancels the command context. The running job's steps are killed. The job's result is still sent to GitHub, with its own context. The session is deleted. Post hooks are skipped, and the job does not report success then.
- **Multi-repo:** the signal stops polling. Workers get 10 seconds to finish running jobs. After that the job context is cancelled, and they get 11 seconds more. The session is deleted when a worker ends within that time.

## Known limits

- The step `shell:` key is not read. Script steps always run with `sh`.
- On the host, script steps run as `sh <file>` without `-e`. A failing line does not stop the script, and the step passes if its last line succeeds. Start the script with `set -e` to get GitHub's behaviour. Docker steps do get `-e` (`driver.ShellArgs`).
- `defaults.run.working-directory` is not read. Set `working-directory` on each step.
- Job folders are not deleted when a job ends.
- Step output is never sent to GitHub.
- The supervisor drops completion errors. Nothing retries a failed completion.
- The supervisor does not log at info level when a job starts.
- A single runner exits after a panic in a job. The OS service restarts it. Supervisor workers go on.
- On the host, a background program whose output goes to a file (`server > server.log 2>&1 &`) goes on after the job. Stop it in a last step with `if: always()`. Exception: on Linux with cgroup limits active, it is stopped when its step ends ([cancelling.md](cancelling.md), item 6).
- The memory watch on macOS, and on Linux without cgroups, ends with the step's script. It does not watch a background program after that.
- Only `node*` actions run. Container jobs cannot run actions, except the built-in `actions/checkout`.
- Lease renewal runs every 50 seconds. No config key changes that.
- What GitHub does with an unacknowledged message, or with a job whose runner died, is not in this repository.
