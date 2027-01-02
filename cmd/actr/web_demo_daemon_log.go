package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// seedDemoDaemonLog writes a small daemon log, with some job output that the dashboard leaves out.
func seedDemoDaemonLog(path string) error {
	const (
		mac   = "cxstatusline-runner-darwin-01"
		linux = "aim-runner-linux-02"
	)
	lines := []string{
		`INFO msg="Daemon started" version=` + GetVersion() + ` runners=2`,
		`WARN msg="Recovered interrupted runs" count=1`,
		`INFO msg="Runner connected" runner=` + mac,
		`INFO msg="Runner connected" runner=` + linux,
	}
	for i := range 40 {
		lines = append(lines,
			fmt.Sprintf(`INFO msg="Job received" runner=%s job=CI run=%d`, linux, 1200+i),
			fmt.Sprintf(`INFO msg="Job finished" runner=%s job=CI result=succeeded duration=1m12s`, linux),
		)
	}
	lines = append(lines,
		`WARN msg="GitHub closed the session, connecting again" runner=`+linux+` attempt=2`,
		`ERROR msg="Cannot reach GitHub" runner=`+mac+` error="net/http: TLS handshake timeout"`,
		`INFO msg="Runner connected" runner=`+mac,
		`INFO msg="Job received" runner=`+mac+` job=release-prebuilt run=1300`,
	)
	now := time.Now()
	var log strings.Builder
	for i, line := range lines {
		at := now.Add(-time.Duration(len(lines)-i) * time.Minute)
		fmt.Fprintf(&log, "time=%s level=%s\n", at.Format("2006-01-02T15:04:05.000Z07:00"), line)
		if strings.Contains(line, "Job received") {
			log.WriteString("[CI] Run actions/checkout@v4\n")
		}
	}
	return os.WriteFile(path, []byte(log.String()), 0o600)
}
