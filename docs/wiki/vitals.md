Checked against v0.5.0.

# Vitals: what the graphs measure

## Short answer

- The CPU and memory graphs show the processes of the running step, not the whole machine. Host values are used only as a fallback. Node actions are not measured: the web chart shows host values for them.
- A falling memory line does not mean the job died. The sampler counts only the members of one process group, and only for the current step.
- Step values and host values can appear in the same line, and they are not the same thing.

## What is measured

- **Sampler.** `TelemetrySampler` in `internal/monitor/telemetry.go` (`Sample`). Each job gets one in `ExecuteJob` (`internal/engine/coordinator.go`, `jobSampler`). It exists only when the monitor server exists.
- **How often.** Every 500 ms while a step runs. The ticker is in `executeWithStreams` (`internal/engine/coordinator.go`).
- **Which process.** `executeStep` sets the sampler target from `OnProcessStart`. The host driver (`internal/driver/host/host.go`) passes the step shell's PID and PGID. The shell is its own group leader (`Setpgid`), so PID = PGID. When the step ends, the target is reset to 0 (`executeWithStreams`, deferred). Node actions and their post hooks do not go through `executeStep`, so no target is set.
- **What is summed.** Step CPU and RSS are summed over every process whose PGID equals the target's PGID.
  - Linux: a scan of `/proc` (`internal/monitor/host_vitals_linux.go`).
  - macOS: `ps -eo pid,pgid,%cpu,rss`, with a 250 ms timeout (`internal/monitor/host_vitals_other.go`).
  - Other systems: no group sum. The sampler uses the fallback below.
- **Fallback.** Only if the group sum finds no process, or errors, the sampler uses the target PID plus its child processes, found recursively (`getAllDescendants`).
- **Process count.** The number of group members (or PID plus children in the fallback). The header shows `PID: n (m procs)`.
- **Host values.** Machine-wide CPU, memory used and total, load, and the disk used by the workspace (`Sample`). They are not per job.
- **Idle sampling.** Between jobs nothing is sampled, with one exception. In both runner modes, `--host-telemetry-interval` (default 0, off) starts a sampler that publishes host values only (`startIdleHostTelemetry` in `cmd/actr/pprof.go`). It also runs during jobs. With one active job, its samples are stored with that run.

## Where it is shown

- **Web, run detail.** The chart "Process & Host Vitals (CPU / Memory)" (`web/src/views/RunDetailView.tsx`). It polls the run's metrics every 2.5 s while the run is active. For each point:
  - memory = step RSS if it is above 0, otherwise host memory used;
  - CPU = step CPU if it is above 0, otherwise host CPU.
  So one line can switch between step values and host values.
- **`actr monitor`, RUN VITALS box** (`internal/tui/telemetry.go`). CPU and RAM show step values. The RAM bar falls back to host memory total when the step RSS is 0.
- **Between jobs.** The monitor shows `● IDLE` after a snapshot with no active job (`applySnapshot` in `internal/tui/dashboard.go` clears the sample). Until that snapshot arrives, the last sample stays on screen. The web chart shows the selected run's stored samples, or a "will stream in real time" note if none exist.

## Why a line can fall

All of these follow from the code above. Which one happened in a given job is not checked.

1. **Processes left the group.** A child that calls `setsid` or `setpgid`, or a wrapper that starts children in their own group, is no longer summed. Only what stayed in the group is left, so the line drops.
2. **Only the newest step is followed.** The target changes at each step start. A background process from an earlier step that is still running is not counted once the next step starts.
3. **The step shell is gone.** If the shell has exited and its group is empty, the PID fallback fails too. Step RSS becomes 0, and the chart shows host memory instead.
4. **Step boundaries.** Job sampling stops between steps. A step's first sample can come before its PID is set, so that point shows host values.

Reported: memory fell from about 2.5 GB to 72 MB while six test processes of 280 to 430 MB each were still running. Cause 1 or cause 2 fits those numbers. Not checked which one happened.

## Docker steps

`internal/driver/docker/docker.go` calls `OnProcessStart(1, 1)`, which is the container's PID 1. Nothing in the code calls `SetTargetContainer`, so the container statistics path is not used. On the host, the sampler then reads process group 1, not the container. Read from the code; not observed. Do not trust the vitals line for Docker steps.

## How to see a job's real processes

```
ps -axo pid,ppid,pgid,etime,command | grep "[s]tep_"
ps -ax -o pid=,pgid=,rss=,command= | awk -v g=<PGID> '$2==g'
```

The first line lists step shells. The second lists members of one group. RSS is in KB. Processes that left the group do not appear in the second list. Find them by parent chain:

```
ps -axo pid,ppid,pgid,rss,command
```

## Known limits

- A falling line is not proof that the job died. Check with `ps` first.
- The count says "procs" for the process group only, not for everything the job started.
- One line can mix step values and host values. The web chart switches between them silently.
- Docker step vitals are not the container's (see above).
- On macOS, a `ps` call slower than 250 ms gives no group data. The sampler then uses the PID fallback.
