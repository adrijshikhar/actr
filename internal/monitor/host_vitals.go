package monitor

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const defaultLinuxClockTickHz = 100.0

// procGroupSnapshot tracks cumulative CPU ticks for a process group so consecutive
// calls compute accurate CPU% without spawning a `ps` subprocess.
type procGroupSnapshot struct {
	pgid      int32
	totalTick uint64
	readAt    time.Time
}

// procStatEntry holds the parsed fields we need from /proc/<pid>/stat.
type procStatEntry struct {
	pid        int32
	pgid       int32
	utime      uint64
	stime      uint64
	numThreads int
	rssPages   uint64
}

// parseProcStat parses a Linux /proc/<pid>/stat line, handling comm fields that
// contain spaces or parentheses by splitting on the last ')'.
func parseProcStat(data []byte) (procStatEntry, error) {
	line := strings.TrimSpace(string(data))
	openIdx := strings.IndexByte(line, '(')
	closeIdx := strings.LastIndexByte(line, ')')
	if openIdx <= 0 || closeIdx <= openIdx {
		return procStatEntry{}, errors.New("malformed /proc/pid/stat")
	}

	pidVal, err := strconv.ParseInt(strings.TrimSpace(line[:openIdx]), 10, 32)
	if err != nil {
		return procStatEntry{}, err
	}

	rest := strings.Fields(line[closeIdx+1:])
	// rest[0] is state (field 3)
	// rest[2] is pgrp (field 5)
	// rest[11] is utime (field 14)
	// rest[12] is stime (field 15)
	// rest[17] is num_threads (field 20)
	// rest[21] is rss in pages (field 24)
	if len(rest) < 22 {
		return procStatEntry{}, errors.New("truncated /proc/pid/stat")
	}

	pgidVal, err := strconv.ParseInt(rest[2], 10, 32)
	if err != nil {
		return procStatEntry{}, err
	}
	utime, err := strconv.ParseUint(rest[11], 10, 64)
	if err != nil {
		return procStatEntry{}, err
	}
	stime, err := strconv.ParseUint(rest[12], 10, 64)
	if err != nil {
		return procStatEntry{}, err
	}
	numThreads, err := strconv.Atoi(rest[17])
	if err != nil {
		numThreads = 0
	}
	rssPages, err := strconv.ParseUint(rest[21], 10, 64)
	if err != nil {
		rssPages = 0
	}

	return procStatEntry{
		pid:        int32(pidVal),
		pgid:       int32(pgidVal),
		utime:      utime,
		stime:      stime,
		numThreads: numThreads,
		rssPages:   rssPages,
	}, nil
}

// sampleProcessGroupFromProc scans procRoot/<pid>/stat directly (no fork/exec)
// and aggregates CPU%, RSS bytes, process count, and thread count for pgid.
func sampleProcessGroupFromProc(
	procRoot string,
	pgid int32,
	pageSize uint64,
	clockTickHz float64,
	now time.Time,
	prev *procGroupSnapshot,
) (cpuPct float64, rss uint64, count int, threads int, next *procGroupSnapshot, err error) {
	if pgid <= 0 {
		return 0, 0, 0, 0, prev, errors.New("invalid pgid")
	}
	if pageSize == 0 {
		pageSize = 4096
	}
	if clockTickHz <= 0 {
		clockTickHz = defaultLinuxClockTickHz
	}

	entries, err := os.ReadDir(procRoot)
	if err != nil {
		return 0, 0, 0, 0, prev, err
	}

	var totalTicks uint64
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		if len(name) == 0 || name[0] < '0' || name[0] > '9' {
			continue
		}
		if _, parseErr := strconv.Atoi(name); parseErr != nil {
			continue
		}
		raw, readErr := os.ReadFile(filepath.Join(procRoot, name, "stat"))
		if readErr != nil {
			continue
		}
		st, statErr := parseProcStat(raw)
		if statErr != nil || st.pgid != pgid {
			continue
		}
		totalTicks += st.utime + st.stime
		rss += st.rssPages * pageSize
		count++
		if st.numThreads > 0 {
			threads += st.numThreads
		} else {
			threads++
		}
	}

	if count == 0 {
		return 0, 0, 0, 0, nil, nil
	}

	if prev != nil && prev.pgid == pgid && !prev.readAt.IsZero() && now.After(prev.readAt) && totalTicks >= prev.totalTick {
		elapsed := now.Sub(prev.readAt).Seconds()
		if elapsed > 0 {
			cpuSec := float64(totalTicks-prev.totalTick) / clockTickHz
			cpuPct = (cpuSec / elapsed) * 100.0
		}
	}

	next = &procGroupSnapshot{
		pgid:      pgid,
		totalTick: totalTicks,
		readAt:    now,
	}
	return cpuPct, rss, count, threads, next, nil
}

// hostVitals holds platform-specific thermal, battery, cpufreq, and cgroup throttling data.
type hostVitals struct {
	HostTempCelsius      float64
	ThermalZone          string
	BatteryPercent       *int
	BatteryTempCelsius   float64
	BatteryCharging      *bool
	CPUFreqMHz           float64
	CPUFreqMaxMHz        float64
	CPUHWMaxMHz          float64
	CPUThrottleRatio     float64
	CgroupThrottledCount uint64
	CgroupThrottledSec   float64
}

func readTrimmedFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func readInt64File(path string) (int64, error) {
	s, err := readTrimmedFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(s, 10, 64)
}

// collectLinuxSysfsVitals gathers thermal, battery, CPU frequency, and cgroup v2 throttling
// metrics from the given sysfs root (normally "/sys") and optional cgroup v2 cpu.stat path.
func collectLinuxSysfsVitals(sysRoot, cgroupCPUStatPath string) hostVitals {
	var v hostVitals

	// 1. Thermal zones — pick the hottest plausible zone (>= 0°C and <= 150°C).
	thermalDir := filepath.Join(sysRoot, "class", "thermal")
	if entries, err := os.ReadDir(thermalDir); err == nil {
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), "thermal_zone") {
				continue
			}
			zoneDir := filepath.Join(thermalDir, entry.Name())
			rawTemp, err := readInt64File(filepath.Join(zoneDir, "temp"))
			if err != nil {
				continue
			}
			tempC := float64(rawTemp)
			switch {
			case rawTemp >= 1000 || rawTemp <= -1000:
				tempC = float64(rawTemp) / 1000.0
			case rawTemp > 150 || rawTemp < -150:
				// Some kernels report thermal zones in tenths of °C (e.g. 385 -> 38.5°C).
				tempC = float64(rawTemp) / 10.0
			}
			if tempC <= 0 || tempC > 150 {
				continue
			}
			if tempC > v.HostTempCelsius {
				v.HostTempCelsius = tempC
				if zType, err := readTrimmedFile(filepath.Join(zoneDir, "type")); err == nil && zType != "" {
					v.ThermalZone = zType
				} else {
					v.ThermalZone = entry.Name()
				}
			}
		}
	}

	// 2. Battery vitals — Android typically exposes "battery", Linux laptops "BAT0"/"BAT1".
	psDir := filepath.Join(sysRoot, "class", "power_supply")
	if entries, err := os.ReadDir(psDir); err == nil {
		for _, entry := range entries {
			name := entry.Name()
			dir := filepath.Join(psDir, name)
			psType, _ := readTrimmedFile(filepath.Join(dir, "type"))
			if !strings.EqualFold(psType, "Battery") && !strings.EqualFold(name, "battery") && !strings.HasPrefix(strings.ToUpper(name), "BAT") {
				continue
			}
			var foundBatteryField bool
			var battPct *int
			var battTemp float64
			var battCharging *bool
			if capVal, err := readInt64File(filepath.Join(dir, "capacity")); err == nil && capVal >= 0 && capVal <= 100 {
				pct := int(capVal)
				battPct = &pct
				foundBatteryField = true
			}
			if tempVal, err := readInt64File(filepath.Join(dir, "temp")); err == nil {
				tempC := float64(tempVal)
				switch {
				case tempVal >= 1000 || tempVal <= -1000:
					tempC = float64(tempVal) / 1000.0
				case tempVal >= 100 || tempVal <= -100:
					// Some kernels report battery temp in tenths of °C (e.g. 365 -> 36.5°C).
					tempC = float64(tempVal) / 10.0
				}
				if tempC > 0 && tempC <= 100 {
					battTemp = tempC
				}
			}
			if status, err := readTrimmedFile(filepath.Join(dir, "status")); err == nil && status != "" {
				charging := strings.EqualFold(status, "Charging") || strings.EqualFold(status, "Full")
				battCharging = &charging
				foundBatteryField = true
			}
			if !foundBatteryField {
				continue
			}
			v.BatteryPercent = battPct
			v.BatteryTempCelsius = battTemp
			v.BatteryCharging = battCharging
			break
		}
	}

	// 3. CPU frequency & per-core thermal capping across online cores.
	// Compute throttle ratio per core and take the worst (max) so heterogeneous
	// big.LITTLE / P+E topologies don't dilute throttling on performance cores.
	cpuDir := filepath.Join(sysRoot, "devices", "system", "cpu")
	if entries, err := os.ReadDir(cpuDir); err == nil {
		var curSum, maxSum, hwMaxSum float64
		var curCount, maxCount, hwMaxCount int
		var worstThrottleRatio float64
		for _, entry := range entries {
			name := entry.Name()
			if !strings.HasPrefix(name, "cpu") || len(name) == 3 {
				continue
			}
			suffix := name[3:]
			if _, err := strconv.Atoi(suffix); err != nil {
				continue
			}
			freqDir := filepath.Join(cpuDir, name, "cpufreq")
			if khz, err := readInt64File(filepath.Join(freqDir, "scaling_cur_freq")); err == nil && khz > 0 {
				curSum += float64(khz) / 1000.0
				curCount++
			}
			var coreMax, coreHWMax int64
			if khz, err := readInt64File(filepath.Join(freqDir, "scaling_max_freq")); err == nil && khz > 0 {
				coreMax = khz
				maxSum += float64(khz) / 1000.0
				maxCount++
			}
			if khz, err := readInt64File(filepath.Join(freqDir, "cpuinfo_max_freq")); err == nil && khz > 0 {
				coreHWMax = khz
				hwMaxSum += float64(khz) / 1000.0
				hwMaxCount++
			}
			if coreMax > 0 && coreHWMax > 0 && coreMax < coreHWMax {
				ratio := 1.0 - (float64(coreMax) / float64(coreHWMax))
				if ratio > 1 {
					ratio = 1
				}
				if ratio > worstThrottleRatio {
					worstThrottleRatio = ratio
				}
			}
		}
		if curCount > 0 {
			v.CPUFreqMHz = curSum / float64(curCount)
		}
		if maxCount > 0 {
			v.CPUFreqMaxMHz = maxSum / float64(maxCount)
		}
		if hwMaxCount > 0 {
			v.CPUHWMaxMHz = hwMaxSum / float64(hwMaxCount)
		}
		v.CPUThrottleRatio = worstThrottleRatio
	}

	// 4. Optional cgroup v2 cpu.stat throttling counters.
	if cgroupCPUStatPath != "" {
		if data, err := os.ReadFile(cgroupCPUStatPath); err == nil {
			nrThrottled, throttledUsec := parseCgroupCPUStat(data)
			v.CgroupThrottledCount = nrThrottled
			if throttledUsec > 0 {
				v.CgroupThrottledSec = float64(throttledUsec) / 1_000_000.0
			}
		}
	}

	return v
}

func parseCgroupCPUStat(data []byte) (nrThrottled uint64, throttledUsec uint64) {
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "nr_throttled":
			if v, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
				nrThrottled = v
			}
		case "throttled_usec":
			if v, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
				throttledUsec = v
			}
		}
	}
	return nrThrottled, throttledUsec
}
