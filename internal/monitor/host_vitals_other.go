//go:build !linux

package monitor

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var supportsProcessGroupSampling = runtime.GOOS == "darwin"

func sampleProcessGroupPlatform(pgid int32, now time.Time, prev *procGroupSnapshot) (cpu float64, rss uint64, count int, threads int, next *procGroupSnapshot, err error) {
	cpu, rss, count, err = sampleProcessGroupPS(pgid)
	return cpu, rss, count, 0, nil, err
}

func sampleProcessGroupPS(pgid int32) (cpu float64, rss uint64, count int, err error) {
	if pgid <= 0 {
		return 0, 0, 0, errors.New("invalid pgid")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
	defer cancel()

	cmd := exec.CommandContext(ctx, "ps", "-eo", "pid,pgid,%cpu,rss") // #nosec G204 -- fixed args
	out, err := cmd.Output()
	if err != nil {
		return 0, 0, 0, err
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) <= 1 {
		return 0, 0, 0, nil
	}
	pgidStr := strconv.Itoa(int(pgid))
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[1] != pgidStr {
			continue
		}
		cVal, errC := strconv.ParseFloat(fields[2], 64)
		rssKB, errM := strconv.ParseUint(fields[3], 10, 64)
		if errC == nil && errM == nil {
			cpu += cVal
			rss += rssKB * 1024
			count++
		}
	}
	return cpu, rss, count, nil
}

func collectPlatformHostVitals(_ int32) hostVitals {
	return hostVitals{}
}
