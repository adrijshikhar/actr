package monitor

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func makeFakeProcStat(pid int, comm string, pgid int, utime, stime uint64, threads int, rssPages uint64) string {
	// Fields after (comm): state(3) ppid(4) pgrp(5) session(6) tty(7) tpgid(8) flags(9)
	// minflt(10) cminflt(11) majflt(12) cmajflt(13) utime(14) stime(15) cutime(16) cstime(17)
	// priority(18) nice(19) num_threads(20) itrealvalue(21) starttime(22) vsize(23) rss(24)
	return fmt.Sprintf(
		"%d (%s) S 1 %d %d 0 -1 0 0 0 0 0 %d %d 0 0 20 0 %d 0 100 0 %d\n",
		pid, comm, pgid, pgid, utime, stime, threads, rssPages,
	)
}

func TestParseProcStat_HandlesSpacesAndParens(t *testing.T) {
	raw := makeFakeProcStat(1234, "node (worker 1)", 1200, 150, 50, 8, 256)
	entry, err := parseProcStat([]byte(raw))
	require.NoError(t, err)
	assert.Equal(t, int32(1234), entry.pid)
	assert.Equal(t, int32(1200), entry.pgid)
	assert.Equal(t, uint64(150), entry.utime)
	assert.Equal(t, uint64(50), entry.stime)
	assert.Equal(t, 8, entry.numThreads)
	assert.Equal(t, uint64(256), entry.rssPages)
}

func TestSampleProcessGroupFromProc_DeltaCPUAndAggregation(t *testing.T) {
	procRoot := t.TempDir()
	// Two processes in pgid 500 and one unrelated process in pgid 999
	writeTestFile(t, filepath.Join(procRoot, "500", "stat"), makeFakeProcStat(500, "sh", 500, 100, 20, 1, 10))
	writeTestFile(t, filepath.Join(procRoot, "501", "stat"), makeFakeProcStat(501, "go", 500, 200, 30, 6, 40))
	writeTestFile(t, filepath.Join(procRoot, "999", "stat"), makeFakeProcStat(999, "other", 999, 999, 999, 2, 100))

	t0 := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	cpu0, rss0, count0, threads0, snap0, err := sampleProcessGroupFromProc(procRoot, 500, 4096, 100, t0, nil)
	require.NoError(t, err)
	assert.Equal(t, 0.0, cpu0)
	assert.Equal(t, uint64(50*4096), rss0)
	assert.Equal(t, 2, count0)
	assert.Equal(t, 7, threads0)
	require.NotNil(t, snap0)

	// Advance ticks by 150 (= 1.5 CPU seconds at 100 Hz) over 2 wall seconds => 75% CPU
	writeTestFile(t, filepath.Join(procRoot, "500", "stat"), makeFakeProcStat(500, "sh", 500, 150, 20, 1, 10))
	writeTestFile(t, filepath.Join(procRoot, "501", "stat"), makeFakeProcStat(501, "go", 500, 280, 50, 8, 60))

	t1 := t0.Add(2 * time.Second)
	cpu1, rss1, count1, threads1, snap1, err := sampleProcessGroupFromProc(procRoot, 500, 4096, 100, t1, snap0)
	require.NoError(t, err)
	assert.InDelta(t, 75.0, cpu1, 0.01)
	assert.Equal(t, uint64(70*4096), rss1)
	assert.Equal(t, 2, count1)
	assert.Equal(t, 9, threads1)
	require.NotNil(t, snap1)
}

func TestCollectLinuxSysfsVitals_ThermalBatteryHeterogeneousCPUAndCgroup(t *testing.T) {
	sysRoot := t.TempDir()

	// Thermal zones: millidegrees and tenths of °C
	writeTestFile(t, filepath.Join(sysRoot, "class", "thermal", "thermal_zone0", "type"), "battery\n")
	writeTestFile(t, filepath.Join(sysRoot, "class", "thermal", "thermal_zone0", "temp"), "36500\n")
	writeTestFile(t, filepath.Join(sysRoot, "class", "thermal", "thermal_zone1", "type"), "cpu-big\n")
	writeTestFile(t, filepath.Join(sysRoot, "class", "thermal", "thermal_zone1", "temp"), "68200\n")
	writeTestFile(t, filepath.Join(sysRoot, "class", "thermal", "thermal_zone2", "type"), "gpu\n")
	writeTestFile(t, filepath.Join(sysRoot, "class", "thermal", "thermal_zone2", "temp"), "541\n")

	// Power supply: non-battery charger ignored, real battery read
	writeTestFile(t, filepath.Join(sysRoot, "class", "power_supply", "usb", "type"), "USB\n")
	writeTestFile(t, filepath.Join(sysRoot, "class", "power_supply", "battery", "type"), "Battery\n")
	writeTestFile(t, filepath.Join(sysRoot, "class", "power_supply", "battery", "capacity"), "74\n")
	writeTestFile(t, filepath.Join(sysRoot, "class", "power_supply", "battery", "temp"), "348\n")
	writeTestFile(t, filepath.Join(sysRoot, "class", "power_supply", "battery", "status"), "Charging\n")

	// Heterogeneous big.LITTLE CPU: cpu0 little unthrottled, cpu4 big throttled by 50%
	writeTestFile(t, filepath.Join(sysRoot, "devices", "system", "cpu", "cpu0", "cpufreq", "scaling_cur_freq"), "1800000\n")
	writeTestFile(t, filepath.Join(sysRoot, "devices", "system", "cpu", "cpu0", "cpufreq", "scaling_max_freq"), "1800000\n")
	writeTestFile(t, filepath.Join(sysRoot, "devices", "system", "cpu", "cpu0", "cpufreq", "cpuinfo_max_freq"), "1800000\n")

	writeTestFile(t, filepath.Join(sysRoot, "devices", "system", "cpu", "cpu4", "cpufreq", "scaling_cur_freq"), "1200000\n")
	writeTestFile(t, filepath.Join(sysRoot, "devices", "system", "cpu", "cpu4", "cpufreq", "scaling_max_freq"), "1400000\n")
	writeTestFile(t, filepath.Join(sysRoot, "devices", "system", "cpu", "cpu4", "cpufreq", "cpuinfo_max_freq"), "2800000\n")

	cgStatPath := filepath.Join(t.TempDir(), "cpu.stat")
	writeTestFile(t, cgStatPath, "usage_usec 123456\nnr_throttled 17\nthrottled_usec 2500000\n")

	v := collectLinuxSysfsVitals(sysRoot, cgStatPath)
	assert.InDelta(t, 68.2, v.HostTempCelsius, 0.01)
	assert.Equal(t, "cpu-big", v.ThermalZone)
	require.NotNil(t, v.BatteryPercent)
	assert.Equal(t, 74, *v.BatteryPercent)
	assert.InDelta(t, 34.8, v.BatteryTempCelsius, 0.01)
	require.NotNil(t, v.BatteryCharging)
	assert.True(t, *v.BatteryCharging)

	assert.InDelta(t, 1500.0, v.CPUFreqMHz, 0.1)
	assert.InDelta(t, 1600.0, v.CPUFreqMaxMHz, 0.1)
	assert.InDelta(t, 2300.0, v.CPUHWMaxMHz, 0.1)
	// Per-core worst throttle ratio MUST reflect cpu4 (50%), not the diluted average!
	assert.InDelta(t, 0.50, v.CPUThrottleRatio, 0.001)
	assert.Equal(t, uint64(17), v.CgroupThrottledCount)
	assert.InDelta(t, 2.5, v.CgroupThrottledSec, 0.001)
}

func TestComputeIORates(t *testing.T) {
	t0 := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	cur := ioSnapshot{rxBytes: 1000, txBytes: 500, readBytes: 4000, writeBytes: 2000, readAt: t0}

	// First sample has no baseline
	rx, tx, rd, wr := computeIORates(nil, cur)
	assert.Equal(t, uint64(0), rx+tx+rd+wr)

	// 2 seconds later
	next := ioSnapshot{rxBytes: 3000, txBytes: 1500, readBytes: 10000, writeBytes: 1000, readAt: t0.Add(2 * time.Second)}
	rx, tx, rd, wr = computeIORates(&cur, next)
	assert.Equal(t, uint64(1000), rx)
	assert.Equal(t, uint64(500), tx)
	assert.Equal(t, uint64(3000), rd)
	// writeBytes counter reset (< prev) must safely report 0, not underflow
	assert.Equal(t, uint64(0), wr)
}
