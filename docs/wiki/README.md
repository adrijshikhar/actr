Checked against v0.5.0.

# actr wiki

actr is a GitHub Actions self-hosted runner written in Go. It runs on your own machine as a background service, takes jobs from GitHub, and runs their steps on that machine. It keeps a local history of runs that you can browse with `actr monitor` or a web dashboard.

To install and register a runner, read the [repository README](../../README.md).

## You want to know ... -> read this page

| You want to know ... | Read this page |
|---|---|
| What actr is, what it is not, and which parts it has | [what-and-why.md](what-and-why.md) |
| Every step from `actr register` to a finished job | [life-of-a-job.md](life-of-a-job.md) |
| The runner states | [runner-states.md](runner-states.md) |
| Cancelling a job | [cancelling.md](cancelling.md) |
| Step logs and where they are stored | [logs.md](logs.md) |
| Own build caches for jobs | [build-caches.md](build-caches.md) |
| Vitals and telemetry | [vitals.md](vitals.md) |
| Which workflow features work | [workflow-support.md](workflow-support.md) |
| Android and Termux | [android.md](android.md) |
| Using actr from another computer; access keys | [remote.md](remote.md) |
| Managing several servers in one dashboard | [remote.md](remote.md#several-servers) |
| Which folder holds which file | [what-and-why.md](what-and-why.md#the-folder-actr) |
| Why the design rules exist | [PRINCIPLES.md](../../PRINCIPLES.md) |
| How to install and register | [repository README](../../README.md) |

## Limits to know first

These are gaps in v0.5.0. They are easy to mistake for a crash or for a passing job.

1. **A failing line does not stop a multi-line `run:` script on the host.** The step takes the exit code of its last line, so it can pass although an earlier command failed. Start such a script with `set -e`. See [life-of-a-job.md](life-of-a-job.md#known-limits).
2. **The runner can look offline at GitHub while a job runs.** With all slots in use, the runner does not poll GitHub. See [runner-states.md](runner-states.md).
3. **Cancel at GitHub stops the running step only after about five to six minutes.** actr does not handle GitHub's cancel message, and notices the cancel when GitHub has ended the job. See [cancelling.md](cancelling.md).
4. **Step logs are on this machine, not at GitHub.** No code path uploads step output to GitHub. See [life-of-a-job.md](life-of-a-job.md#10-run-the-steps).
5. **`defaults.run.working-directory` is ignored.** The job parser never reads the `defaults` block. Set `working-directory` on each step instead. See [life-of-a-job.md](life-of-a-job.md#known-limits).
6. **A step with both a `name:` and an `id:` loses its id.** `steps.<id>.outputs.*` is then empty. Remove the `name:` from that step, or pass the value through `$GITHUB_ENV`. See [workflow-support.md](workflow-support.md#steps).
7. **With several servers (added after v0.5.0), a wrong saved key can go unnoticed.** A server that asks for no login accepts any key when you add it. You see the error only once that server asks for one. See [remote.md](remote.md#several-servers).
