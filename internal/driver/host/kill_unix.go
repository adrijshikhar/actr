//go:build darwin || linux

package host

import (
	"syscall"

	"github.com/adrijshikhar/actr/internal/platform"
)

func killProcessGroupOrPID(pid int) {
	if pid <= 1 {
		return
	}
	pgid, err := syscall.Getpgid(pid)
	_ = platform.KillProcessGroup(pid)
	if err == nil && pgid != pid { // it does not lead a group of its own
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
}
