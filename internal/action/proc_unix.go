//go:build unix || darwin || linux

package action

import (
	"os/exec"
	"syscall"

	"github.com/adrijshikhar/actr/internal/platform"
)

func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessGroup(cmd *exec.Cmd) error {
	if cmd == nil || cmd.Process == nil || cmd.Process.Pid <= 0 {
		return nil
	}
	return platform.KillProcessGroup(cmd.Process.Pid)
}
