package monitor

import (
	"context"
	"encoding/json"
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/docker/docker/api/types/container"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

type ioSnapshot struct {
	rxBytes    uint64
	txBytes    uint64
	readBytes  uint64
	writeBytes uint64
	readAt     time.Time
}

type containerMetrics struct {
	cpu    float64
	rss    uint64
	procs  int
	rxRate uint64
	txRate uint64
	readAt time.Time
}

type TelemetrySampler struct {
	mu           sync.RWMutex
	sampleMu     sync.Mutex
	pid          int32
	pgid         int32
	workspaceDir string
	traceID      string
	spanID       string
	stepName     string
	stepStarted  time.Time

	// Docker container targeting
	containerID     string
	dockerCli       DockerStatsClient
	containerCancel context.CancelFunc
	containerGen    uint64
	cStatsMu        sync.RWMutex
	containerStats  *containerMetrics

	// Host delta snapshots (protected by sampleMu)
	prevCPUTimes  *cpu.TimesStat
	prevProcGroup *procGroupSnapshot
	prevNetIO     *ioSnapshot
	prevDiskIO    *ioSnapshot
}

func NewTelemetrySampler() *TelemetrySampler {
	return &TelemetrySampler{}
}

func (s *TelemetrySampler) SetTargetPID(pid int32, pgid int32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pid = pid
	s.pgid = pgid
}

func (s *TelemetrySampler) SetTargetContainer(containerID string, cli DockerStatsClient) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.containerCancel != nil {
		s.containerCancel()
		s.containerCancel = nil
	}

	s.containerGen++
	gen := s.containerGen
	s.containerID = containerID
	s.dockerCli = cli

	s.cStatsMu.Lock()
	s.containerStats = nil
	s.cStatsMu.Unlock()

	if containerID == "" || cli == nil {
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.containerCancel = cancel

	go s.streamContainerStats(ctx, gen, containerID, cli)
}

func (s *TelemetrySampler) streamContainerStats(ctx context.Context, gen uint64, containerID string, cli DockerStatsClient) {
	resp, err := cli.ContainerStats(ctx, containerID, true)
	if err != nil || resp.Body == nil {
		return
	}
	var closeOnce sync.Once
	closeBody := func() {
		closeOnce.Do(func() {
			_ = resp.Body.Close()
		})
	}
	defer closeBody()

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			closeBody()
		case <-done:
		}
	}()

	dec := json.NewDecoder(resp.Body)
	var prevCPU, prevSystem uint64
	var prevRx, prevTx uint64
	var lastNetTime time.Time

	for {
		if ctx.Err() != nil {
			return
		}
		var v container.StatsResponse
		if err := dec.Decode(&v); err != nil {
			return
		}

		sampleTime := v.Read
		if sampleTime.IsZero() {
			sampleTime = time.Now()
		}

		cpu := CalculateDockerCPUPercent(&v, prevCPU, prevSystem)
		if v.CPUStats.CPUUsage.TotalUsage > 0 {
			prevCPU = v.CPUStats.CPUUsage.TotalUsage
		}
		if v.CPUStats.SystemUsage > 0 {
			prevSystem = v.CPUStats.SystemUsage
		}

		rss := CalculateDockerMemoryRSS(v.MemoryStats)
		rx, tx := CalculateDockerNetworkIO(v.Networks)

		var rxRate, txRate uint64
		if !lastNetTime.IsZero() && sampleTime.After(lastNetTime) {
			dur := sampleTime.Sub(lastNetTime).Seconds()
			if dur > 0 {
				if rx >= prevRx {
					rxRate = uint64(float64(rx-prevRx) / dur)
				}
				if tx >= prevTx {
					txRate = uint64(float64(tx-prevTx) / dur)
				}
			}
		}
		lastNetTime = sampleTime
		prevRx = rx
		prevTx = tx

		var procs int
		if v.PidsStats.Current > math.MaxInt32 {
			procs = math.MaxInt32
		} else {
			procs = int(v.PidsStats.Current) // #nosec G115 -- bounded above
		}
		if procs <= 0 && v.NumProcs > 0 {
			if uint64(v.NumProcs) > math.MaxInt32 {
				procs = math.MaxInt32
			} else {
				procs = int(v.NumProcs)
			}
		}
		if procs <= 0 {
			procs = 1
		}

		s.mu.RLock()
		active := s.containerGen == gen && ctx.Err() == nil
		if active {
			s.cStatsMu.Lock()
			s.containerStats = &containerMetrics{
				cpu:    cpu,
				rss:    rss,
				procs:  procs,
				rxRate: rxRate,
				txRate: txRate,
				readAt: sampleTime,
			}
			s.cStatsMu.Unlock()
		}
		s.mu.RUnlock()
		if !active {
			return
		}
	}
}

func (s *TelemetrySampler) Close() {
	s.SetTargetContainer("", nil)
}

func (s *TelemetrySampler) SetWorkspaceDir(dir string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.workspaceDir = dir
}

func (s *TelemetrySampler) SetTraceContext(traceID, spanID, stepName string, startedAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.traceID = traceID
	s.spanID = spanID
	s.stepName = stepName
	s.stepStarted = startedAt
}

func (s *TelemetrySampler) Sample() (sample *RunnerMetrics) {
	defer func() {
		if r := recover(); r != nil {
			logger.Warn("telemetry sampler recovered from panic", "panic", r)
		}
	}()

	s.sampleMu.Lock()
	defer s.sampleMu.Unlock()

	s.mu.RLock()
	targetPID := s.pid
	targetPGID := s.pgid
	workspaceDir := s.workspaceDir
	traceID := s.traceID
	spanID := s.spanID
	stepName := s.stepName
	stepStarted := s.stepStarted
	targetContainerID := s.containerID
	s.mu.RUnlock()

	now := time.Now()
	sample = &RunnerMetrics{
		Timestamp:      now,
		PID:            targetPID,
		PGID:           targetPGID,
		TraceID:        traceID,
		SpanID:         spanID,
		ActiveStepName: stepName,
	}

	if !stepStarted.IsZero() {
		elapsed := int64(now.Sub(stepStarted).Seconds())
		if elapsed < 0 {
			elapsed = 0
		}
		sample.StepElapsedSec = elapsed
	}

	// Host CPU & Memory (per-sampler delta so concurrent samplers do not contend on gopsutil global state)
	if times, err := cpu.Times(false); err == nil && len(times) > 0 {
		cur := times[0]
		if s.prevCPUTimes != nil {
			prev := *s.prevCPUTimes
			prevTotal := prev.User + prev.System + prev.Idle + prev.Nice + prev.Iowait + prev.Irq + prev.Softirq + prev.Steal
			curTotal := cur.User + cur.System + cur.Idle + cur.Nice + cur.Iowait + cur.Irq + cur.Softirq + cur.Steal
			if curTotal > prevTotal {
				deltaTotal := curTotal - prevTotal
				deltaIdle := cur.Idle - prev.Idle
				busy := ((deltaTotal - deltaIdle) / deltaTotal) * 100.0
				if busy < 0 {
					busy = 0
				} else if busy > 100 {
					busy = 100
				}
				sample.HostCPU = busy
			}
		}
		cp := cur
		s.prevCPUTimes = &cp
	}
	if vMem, err := mem.VirtualMemory(); err == nil && vMem != nil {
		sample.HostMemUsed = vMem.Used
		sample.HostMemTotal = vMem.Total
	}

	// Host Load Average
	if avg, err := load.Avg(); err == nil && avg != nil {
		sample.HostLoad1m = avg.Load1
	}

	// Platform host vitals (Linux/Android sysfs thermal, battery, cpufreq, cgroup throttling)
	vitals := collectPlatformHostVitals(targetPID)
	sample.HostTempCelsius = vitals.HostTempCelsius
	sample.ThermalZone = vitals.ThermalZone
	sample.BatteryPercent = vitals.BatteryPercent
	sample.BatteryTempCelsius = vitals.BatteryTempCelsius
	sample.BatteryCharging = vitals.BatteryCharging
	sample.CPUFreqMHz = vitals.CPUFreqMHz
	sample.CPUFreqMaxMHz = vitals.CPUFreqMaxMHz
	sample.CPUHWMaxMHz = vitals.CPUHWMaxMHz
	sample.CPUThrottleRatio = vitals.CPUThrottleRatio
	sample.CgroupThrottledCount = vitals.CgroupThrottledCount
	sample.CgroupThrottledSec = vitals.CgroupThrottledSec
	if vitals.CgroupThrottledSec > 0 && sample.CPUThrottledSec == 0 {
		sample.CPUThrottledSec = vitals.CgroupThrottledSec
	}

	// Step Process CPU & Memory
	if targetContainerID != "" {
		s.cStatsMu.RLock()
		cStats := s.containerStats
		s.cStatsMu.RUnlock()

		if cStats != nil {
			sample.StepCPU = cStats.cpu
			sample.StepRSSBytes = cStats.rss
			sample.ProcessCount = cStats.procs
			sample.NetRxRate = cStats.rxRate
			sample.NetTxRate = cStats.txRate
		} else {
			sample.ProcessCount = 1
		}
	} else {
		if targetPID > 0 || targetPGID > 0 {
			sampled := false
			if (runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "android") && targetPGID > 0 {
				cpuVal, rssVal, count, threads, nextSnap, err := sampleProcessGroupPlatform(targetPGID, now, s.prevProcGroup)
				if err == nil && count > 0 {
					sample.StepCPU = cpuVal
					sample.StepRSSBytes = rssVal
					sample.ProcessCount = count
					if threads > 0 {
						sample.ThreadCount = threads
					}
					s.prevProcGroup = nextSnap
					sampled = true
				}
			}

			if !sampled && targetPID > 0 {
				if p, err := process.NewProcess(targetPID); err == nil {
					sample.ProcessCount = 1
					if cpuPercent, err := p.CPUPercent(); err == nil {
						sample.StepCPU = cpuPercent
					}
					if memInfo, err := p.MemoryInfo(); err == nil && memInfo != nil {
						sample.StepRSSBytes = memInfo.RSS
					}

					// Aggregate all descendant processes recursively
					descendants := getAllDescendants(p)
					sample.ProcessCount += len(descendants)
					for _, ch := range descendants {
						if cCPU, err := ch.CPUPercent(); err == nil {
							sample.StepCPU += cCPU
						}
						if cMem, err := ch.MemoryInfo(); err == nil && cMem != nil {
							sample.StepRSSBytes += cMem.RSS
						}
					}
				}
			}
		} else {
			s.prevProcGroup = nil
		}

		// Host-driver Network & Disk I/O deltas (previously only populated for Docker)
		s.sampleHostIO(now, sample)
	}

	if sample.ThreadCount <= 0 && sample.PID > 0 {
		if p, err := process.NewProcess(sample.PID); err == nil {
			if numThreads, err := p.NumThreads(); err == nil && numThreads > 0 {
				sample.ThreadCount = int(numThreads)
			}
		}
	}
	if sample.ThreadCount <= 0 {
		if sample.ProcessCount > 0 {
			sample.ThreadCount = sample.ProcessCount
		} else if sample.PID > 0 {
			sample.ThreadCount = 1
		}
	}
	if sample.StepWorkingSetBytes == 0 && sample.StepRSSBytes > 0 {
		sample.StepWorkingSetBytes = sample.StepRSSBytes
	}

	// Workspace Ephemeral Storage
	targetDir := workspaceDir
	if targetDir == "" {
		targetDir = "."
	}
	if usage, err := disk.Usage(targetDir); err == nil && usage != nil {
		sample.DiskUsedBytes = usage.Used
		sample.DiskFreeBytes = usage.Free
		sample.DiskTotalBytes = usage.Total
		if usage.Total > 0 {
			sample.DiskUsedRatio = float64(usage.Used) / float64(usage.Total)
		}
		if usage.InodesFree > 100_000_000_000 {
			sample.DiskInodesFree = 0
		} else {
			sample.DiskInodesFree = usage.InodesFree
		}
	}

	return sample
}

// computeIORates calculates per-second throughput deltas between two cumulative IO snapshots.
func computeIORates(prev *ioSnapshot, cur ioSnapshot) (rxRate, txRate, readRate, writeRate uint64) {
	if prev == nil || prev.readAt.IsZero() || !cur.readAt.After(prev.readAt) {
		return 0, 0, 0, 0
	}
	dur := cur.readAt.Sub(prev.readAt).Seconds()
	if dur <= 0 {
		return 0, 0, 0, 0
	}
	if cur.rxBytes >= prev.rxBytes {
		rxRate = uint64(float64(cur.rxBytes-prev.rxBytes) / dur)
	}
	if cur.txBytes >= prev.txBytes {
		txRate = uint64(float64(cur.txBytes-prev.txBytes) / dur)
	}
	if cur.readBytes >= prev.readBytes {
		readRate = uint64(float64(cur.readBytes-prev.readBytes) / dur)
	}
	if cur.writeBytes >= prev.writeBytes {
		writeRate = uint64(float64(cur.writeBytes-prev.writeBytes) / dur)
	}
	return rxRate, txRate, readRate, writeRate
}

func (s *TelemetrySampler) sampleHostIO(now time.Time, sample *RunnerMetrics) {
	// Populate per-second rates only (not OS boot-cumulative totals) so monitor.Server
	// integrates job-scoped NetRx/NetTx/DiskWritten totals accurately from rate deltas.
	if netStats, err := gnet.IOCounters(false); err == nil && len(netStats) > 0 {
		cur := ioSnapshot{
			rxBytes: netStats[0].BytesRecv,
			txBytes: netStats[0].BytesSent,
			readAt:  now,
		}
		rxRate, txRate, _, _ := computeIORates(s.prevNetIO, cur)
		sample.NetRxRate = rxRate
		sample.NetTxRate = txRate
		s.prevNetIO = &cur
	}

	if diskStats, err := disk.IOCounters(); err == nil && len(diskStats) > 0 {
		var readTotal, writeTotal uint64
		for _, st := range diskStats {
			readTotal += st.ReadBytes
			writeTotal += st.WriteBytes
		}
		cur := ioSnapshot{
			readBytes:  readTotal,
			writeBytes: writeTotal,
			readAt:     now,
		}
		_, _, readRate, writeRate := computeIORates(s.prevDiskIO, cur)
		sample.StepDiskReadRate = readRate
		sample.DiskWriteRate = writeRate
		s.prevDiskIO = &cur
	}
}

// sampleProcessGroup aggregates CPU%, RSS bytes, and process count for pgid using
// direct /proc scanning on Linux and ps -eo on other Unix platforms.
func sampleProcessGroup(pgid int32) (cpu float64, rss uint64, count int, err error) {
	cpu, rss, count, _, _, err = sampleProcessGroupPlatform(pgid, time.Now(), nil)
	return cpu, rss, count, err
}

// getAllDescendants recursively gathers all descendant processes of p, guarding against PID cycles.
func getAllDescendants(p *process.Process) []*process.Process {
	if p == nil {
		return nil
	}
	visited := map[int32]struct{}{p.Pid: {}}
	var all []*process.Process
	var walk func(cur *process.Process)
	walk = func(cur *process.Process) {
		children, err := cur.Children()
		if err != nil || len(children) == 0 {
			return
		}
		for _, ch := range children {
			if ch == nil {
				continue
			}
			if _, seen := visited[ch.Pid]; seen {
				continue
			}
			visited[ch.Pid] = struct{}{}
			all = append(all, ch)
			walk(ch)
		}
	}
	walk(p)
	return all
}
