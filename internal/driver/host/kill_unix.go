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
	_ = platform.KillProcessGroup(pid)
	// pid may not lead a group of its own.
	_ = syscall.Kill(pid, syscall.SIGKILL)
}
