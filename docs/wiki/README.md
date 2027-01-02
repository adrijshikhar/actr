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
| Letting an agent such as Claude Code look at actr over MCP | [remote.md](remote.md#connect-an-agent) |
| Which folder holds which file | [what-and-why.md](what-and-why.md#the-folder-actr) |
| Why the design rules exist | [PRINCIPLES.md](../../PRINCIPLES.md) |
| How to install and register | [repository README](../../README.md) |

## Limits to know first

These are gaps in v0.5.0. They are easy to mistake for a crash or for a passing job.

1. **A failing line does not stop a multi-line `run:` script on the host.** The step takes the exit code of its last line, so it can pass although an earlier command failed. Start such a script with `set -e`. See [life-of-a-job.md](life-of-a-job.md#known-limits).
2. **The runner can look offline at GitHub while it stops.** It does not poll while it waits for running jobs to finish, and a cancel in that time is late. See [runner-states.md](runner-states.md).
3. **A cancel right at the start of a job can take over five minutes.** GitHub's cancel message stops a running job. One that arrives while actr still fetches the job is missed, and actr notices it only at a lease renewal. See [cancelling.md](cancelling.md#known-limits).
4. **Step logs are on this machine, not at GitHub.** No code path uploads step output to GitHub. See [life-of-a-job.md](life-of-a-job.md#10-run-the-steps).
5. **`defaults.run.working-directory` is ignored.** The job parser never reads the `defaults` block. Set `working-directory` on each step instead. See [life-of-a-job.md](life-of-a-job.md#known-limits).
6. **A step with both a `name:` and an `id:` loses its id.** `steps.<id>.outputs.*` is then empty. Remove the `name:` from that step, or pass the value through `$GITHUB_ENV`. See [workflow-support.md](workflow-support.md#steps).
