//go:build linux

package monitor

import (
	"fmt"
	"os"
	"time"
)

const supportsProcessGroupSampling = true

func sampleProcessGroupPlatform(pgid int32, now time.Time, prev *procGroupSnapshot) (cpu float64, rss uint64, count int, threads int, next *procGroupSnapshot, err error) {
	pageSize := uint64(os.Getpagesize())
	return sampleProcessGroupFromProc("/proc", pgid, pageSize, defaultLinuxClockTickHz, now, prev)
}

func collectPlatformHostVitals(targetPID int32) hostVitals {
	cgroupStat := ""
	if targetPID > 0 {
		candidate := fmt.Sprintf("/sys/fs/cgroup/actr/job-%d/cpu.stat", targetPID)
		if _, err := os.Stat(candidate); err == nil {
			cgroupStat = candidate
		}
	}
	if cgroupStat == "" {
		if _, err := os.Stat("/sys/fs/cgroup/cpu.stat"); err == nil {
			cgroupStat = "/sys/fs/cgroup/cpu.stat"
		}
	}
	return collectLinuxSysfsVitals("/sys", cgroupStat)
}
