Checked against v0.5.0.

# Which GitHub Actions features work with actr

actr runs each job's steps with `sh` on your machine, or in one Docker container when the job sets `container:`. GitHub decides which jobs reach actr. Some YAML keys have no effect. The tables say which ones.

Short rules:

- Put `working-directory:` on every step that needs it. `defaults.run` is ignored.
- There is no `shell:` support. Write POSIX shell.
- The host does not add `set -e`. Add it yourself.
- Use runner labels in the case actr sends: `macOS`, `Linux`, `Windows`, `Android`, `ARM64`, `X64`.

Status values: **works**, **partly**, **no**, **done by GitHub** (GitHub handles it before the job reaches actr), **not checked** (the code gives no clear answer). File names are under `internal/`.

## Jobs and runners

| feature | status | what actr does | what to write instead |
|---|---|---|---|
| `runs-on` | done by GitHub | actr registers the labels `self-hosted`, the OS, the arch and any `--labels` values (`protocol/register.go` `RegisterRunner`, `platform/platform.go` `runnerOSFor`, `runnerArchFor`). GitHub does the matching. | `runs-on: [self-hosted, macOS, ARM64]` |
| `container` | partly | Job level only. The whole job runs in one container (`engine/coordinator.go` `resolveDriver`). Uses `image`, `env` and `volumes` (`driver/docker/docker.go` `PrepareJob`). `options` and `ports` are ignored. A Docker daemon must be reachable. With several repositories, the repository also needs `driver: docker` (`supervisor/worker.go` `NewRepoWorker`), and then runs only `container:` jobs. | Use `image`, `env`, `volumes`. Do not rely on `options` or `ports`. |
| `services` | no | Not read. No service container starts. If a job has no `container:` but the job message lists containers, `protocol/runservice.go` `extractJobContainer` takes the one with alias `container`, else the first, as the job container. | Start the service yourself in a `run:` step. |
| `concurrency` | done by GitHub | Not read. actr registers each runner with `MaxParallelism: 1` (`register.go`). | Nothing. |
| `strategy.matrix` | done by GitHub | GitHub expands the matrix and resolves `runs-on`. actr runs one job per entry. `matrix.*` is read from the job message for `if` and `env` (`engine/coordinator.go` `hydrateJobEnvironment`). | `runs-on: ${{ matrix.runner }}` |
| `needs` | done by GitHub | `needs.*` comes from the job message. | Nothing. |
| job `outputs` | partly | At job end actr sends the `GITHUB_OUTPUT` values of successful steps as job outputs (`ExecuteJob`). A value that contains a masked secret is left out. It does not check the job's declared `outputs:`. If two steps write the same name, the later value wins. | Declare `outputs:` on the job, and write values with `echo "name=value" >> "$GITHUB_OUTPUT"`. |
| job `if` | done by GitHub | Not read. | Nothing. |
| job `timeout-minutes` | no | Not read. The only job timeout is actr's `limits: timeout:` in the runner config (`config/config.go`, `ExecuteJob`). Whether GitHub enforces `timeout-minutes` was not checked. | Set `limits:` and `timeout:` in the runner config. |
| `permissions` | done by GitHub | GitHub applies it when it issues the token. actr passes on the token from the job message (`protocol/runservice.go` `applyVariablesAndSecrets`). | Nothing. |
| `defaults.run.working-directory` | no | Not read. Only the step's own `working-directory` counts (`parseJobSteps`). | Put `working-directory:` on each step. |
| `defaults.run.shell` | no | Not read. | See step `shell`. |

Example. `defaults.run` is ignored, so set `working-directory` on the step itself. Without it, `npm ci` runs in the top folder:

```yaml
- run: npm ci
  working-directory: web   # the step's own key works; defaults.run does not
```

## Steps

| feature | status | what actr does | what to write instead |
|---|---|---|---|
| `run` | works | The script is written to a file and run with `sh` (`driver/host/host.go` `ExecuteStep`). `${{ }}` in the script is evaluated first (`engine/coordinator.go` `runScriptOrCheckoutStep`). | POSIX shell. |
| step `shell` | no | Not read (`protocol/runservice.go` `rawStep` has no such field). The host always runs `sh` with no `-e`, so a failed command in the middle does not stop the step. A container step runs `sh -e` (`driver.ShellArgs`). | Start the script with `set -e`. For bash-only syntax: `run: bash -c 'set -eo pipefail; ...'`, if bash exists on the host. Not checked on every system. |
| step `working-directory` | works | Relative to the job folder. A path that leaves the job folder is refused (`executeJobStep`). Exception: a container job accepts any absolute path. | `working-directory: web` |
| `env` on the workflow | partly | actr uses the env that the job message has. Whether GitHub copies workflow-level `env` into each job was not checked. | Put `env:` on the job or the step. |
| `env` on the job | works | Read into the job environment (`hydrateJobEnvironment`). Forbidden names are dropped (next row). | `env:` |
| `env` on the step | works | Read in `prepareStepEnvironment`. An empty value is looked up in the actr vault (see Secrets). | `env: { NAME: "${{ secrets.NAME }}" }` |
| forbidden env names | no | Dropped without a message (`isForbiddenEnvKey`), in any letter case: `PATH`, `RUNNER_TEMP`, `RUNNER_TOOL_CACHE`, `RUNNER_WORKSPACE`, `GITHUB_ENV`, `GITHUB_OUTPUT`, `GITHUB_STATE`, `GITHUB_PATH`, `GITHUB_WORKSPACE`, `GITHUB_ACTION_PATH`, `NODE_OPTIONS`, `LD_PRELOAD`, `LD_LIBRARY_PATH`, `DYLD_INSERT_LIBRARIES`, `DYLD_LIBRARY_PATH`, `BASH_ENV`, `ENV`, `IFS`, `SHELLOPTS`, `BASHOPTS`, `GIT_SSH_COMMAND`, `GIT_ASKPASS`, `GIT_EXEC_PATH`, `PYTHONPATH`, `PYTHONSTARTUP`, `RUBYOPT`, `PERL5OPT`, `JAVA_TOOL_OPTIONS`, and any name that starts with `ACTR_` or `GIT_CONFIG_`. | To change `PATH`, use `echo "dir" >> "$GITHUB_PATH"`. |
| `if` | partly | Checked in `shouldExecuteStep`. No `if` means `success()`. A step without a status function is skipped after a failure. An unknown function returns nothing; the whole condition decides, so `unknown() \|\| true` still runs. A syntax error skips the step. | Write `if: always()` or `if: failure()` when you need them. Use only the functions in the next row. |
| expression functions | partly | Supported in `engine/expression.go` `evalCall`: `success`, `always`, `failure`, `cancelled`, `contains`, `startsWith`, `endsWith`, `format`, `join`, `toJSON`, `fromJSON`, `hashFiles`, and `eq`, `ne`, `and`, `or`, `not`. Operators: `==`, `!=`, `<`, `<=`, `>`, `>=`, `&&`, `\|\|`, `!`. Other names, for example `toLower` and `toUpper`, return nothing. | Do not use functions outside the list. `hashFiles` with globs and `!` exclusions is covered by `engine/coordinator_test.go`. |
| `continue-on-error` | no | Not read. Any failed step marks the job as failed (`executeJobStep`). | Add `if: always()` to the steps after it. The job still ends as failed. |
| step `timeout-minutes` | no | Not read. | Wrap the command in your own timeout tool. |
| step `id` and `steps.<id>.outputs` | partly | Works when the step has no `name:`, or `name:` equals `id:`. Otherwise the `id` is lost and `steps.<id>.outputs.*` is empty (`parseJobSteps`, `ingestStepCommandFiles`). A value that contains a masked secret is not sent to GitHub; later steps can still read it. | Remove `name:` from that step. Or `echo "TAG=v1" >> "$GITHUB_ENV"`, then `${{ env.TAG }}` in later steps. |
| `steps.<id>.outcome` and `.conclusion` | no | Only `outputs` is set. | Write your own output, as above. |
| `GITHUB_ENV` | works | Read after each successful step (`IngestEnvFile`). Same forbidden list. | `echo "FOO=bar" >> "$GITHUB_ENV"` |
| `GITHUB_PATH` | works | Prepended to `PATH` for later steps (`IngestPathFile`). | `echo "$HOME/bin" >> "$GITHUB_PATH"` |
| `GITHUB_STATE` | works | Passed to the post step as `STATE_<NAME>` (`executeSinglePostHook`). | `echo "dir=/x" >> "$GITHUB_STATE"`, then read `$STATE_DIR` in the post step. |
| `GITHUB_STEP_SUMMARY` | no | actr does not set it. | Write your own file. |
| `::add-mask::` | works | The value is masked in later output (`writeFormattedLine`, `parseAddMask`). | `echo "::add-mask::$TOKEN"` |
| `::group::`, `::endgroup::`, `::notice::`, `::warning::`, `::error::`, `::debug::` | works | Shown in the log in their own form (`formatWorkflowCommand`). | Use as usual. |
| `::set-output`, `::save-state`, `::add-path` | no | Hidden from the log, and not applied (`isSuppressedWorkflowCommand`). | `$GITHUB_OUTPUT`, `$GITHUB_STATE`, `$GITHUB_PATH` |
| `::set-env` | no | Not handled. The line is printed as text. | `$GITHUB_ENV` |

## Actions (`uses`)

| feature | status | what actr does | what to write instead |
|---|---|---|---|
| JavaScript action (`runs.using: node...`) | works | Downloaded from `codeload.github.com` (`action/resolver.go` `Resolve`). Run with the host's Node (`action/node.go` `Detect`; a configured path first, then `ACTR_NODE_PATH`, then `PATH`). `with:` values become `INPUT_*` variables (`action/runner.go` `BuildActionEnvironment`). No token is sent, so public repositories only. | `uses: owner/repo@v4` |
| node version in `action.yml` | partly | Not read. The host's Node runs the action, whatever `node20` or `node16` says. | Install the Node the action needs on the host. |
| composite action | no | Refused with "unsupported action runner" (`engine/coordinator.go` `executeActionStep`). | Copy its steps into your workflow. |
| Docker action | no | Refused the same way. | `run: docker run ...`, if Docker is on the host. |
| local action `./path` | no | `action/resolver.go` `parseActionRef` needs `owner/repo`. The `.` segment is refused (`isValidRefSegment`). The exact reference the service sends for a local action was not checked. | Copy the steps in, or move the action to its own repository. |
| private action repository | no | The download sends no token. | Use a public repository, or copy the steps. |
| node action in a container job | no | Refused (`executeActionStep`). | Run that job on the host, or use `run:`. |
| `runs.pre` | no | Parsed (`action/manifest.go`), never run. | Nothing. |
| `runs.post` and `post-if` | works | Host node actions only, not in container jobs (`runActionStepAndQueuePostHook`). Runs after the last step, newest first, also after a failure. `post-if` defaults to `always()` (`executePostHooks`). | Nothing. |
| `actions/checkout` | partly | actr runs its own script, not the action (`isCheckoutStep`, `generateCheckoutScript`). Reads `repository`, `ref` and `path`. A fresh folder is first cloned in full. Then the ref is fetched with `--depth=1`, which leaves the checkout shallow. `fetch-depth`, `submodules`, `lfs`, `token` and `persist-credentials` are ignored. | `uses: actions/checkout@v4`. For full history, add `run: git fetch --unshallow`. For a private repository, that step needs its own Git login: the checkout removes its login helper when it ends. |
| `actions/cache`, `actions/upload-artifact`, `actions/download-artifact` | not checked | They are node actions and would run. The job gets `ACTIONS_CACHE_URL`, `ACTIONS_RUNTIME_URL`, `ACTIONS_RUNTIME_TOKEN` and `ACTIONS_RESULTS_URL` (`hydrateJobEnvironment`). No test runs them. | Try them in a test job first. |
| `actions/setup-*` | not checked | Node-based setup actions run like other node actions. `RUNNER_TOOL_CACHE` and `AGENT_TOOLSDIRECTORY` point to a `_tool` folder in the work folder. Whether installs work was not checked. | Install the tool on the host, then call it from `run:`. |

## Secrets and tokens

| feature | status | what actr does | what to write instead |
|---|---|---|---|
| `secrets.*` | works | Secrets in the job message are read into the `secrets` context and masked in logs (`buildJobMasker`). | `${{ secrets.NAME }}` |
| actr vault | partly | A step `env` value that is empty is looked up in the actr vault, also for untrusted events (`prepareStepEnvironment`). The value is injected only for trusted events (`isTrustedContext`). | `actr secrets set NAME`, then `env: { NAME: "${{ secrets.NAME }}" }`. Multi-repo on Linux or Termux: each repository has its own vault file, so add `--config-dir ~/.actr/repos/<alias>`. |
| pull requests from forks | partly | `isTrustedContext` treats `push`, `workflow_dispatch` and pull requests from the same repository as trusted. Every other event, such as `schedule` or `release`, gets no vault values. That rule covers the actr vault only. It reads `eventName`, `GITHUB_EVENT_NAME` and, for pull requests, `GITHUB_HEAD_REF_REPO` from the job message. Not checked: whether GitHub sends them. Without them, the vault fills nothing. | Run jobs for fork pull requests on a GitHub-hosted runner, not on actr. |
| `GITHUB_TOKEN` | works | Set from the `github` context token as `GITHUB_TOKEN` (`hydrateJobEnvironment`). The inherited host copy is removed (`sanitizeHostEnv`). | `${{ secrets.GITHUB_TOKEN }}` or `$GITHUB_TOKEN` |
