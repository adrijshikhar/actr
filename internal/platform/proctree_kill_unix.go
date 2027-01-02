//go:build unix

package platform

import (
	"errors"
	"os"
	"syscall"
)

// KillProcessGroup kills the process group of pid, and the descendants of pid that left the group.
func KillProcessGroup(pid int) error {
	if pid <= 1 || pid == os.Getpid() {
		return nil
	}
	// Collected first: once their parent is dead they are no longer descendants.
	// shortcut: misses processes that were re-parented or start after this; use cgroups if that matters.
	descendants := Descendants(int32(pid)) // #nosec G115 -- PID fits in int32
	err := syscall.Kill(-pid, syscall.SIGKILL)
	for _, p := range descendants {
		if p.Pid > 1 && int(p.Pid) != os.Getpid() {
			_ = syscall.Kill(int(p.Pid), syscall.SIGKILL)
		}
	}
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

// killLeftoverGroup kills what remains of the group whose leader has exited.
func killLeftoverGroup(pgid int) {
	if pgid <= 1 || pgid == syscall.Getpgrp() {
		return
	}
	if err := syscall.Kill(pgid, 0); !errors.Is(err, syscall.ESRCH) {
		return // a process has the leader's pid again: the number was reused
	}
	_ = syscall.Kill(-pgid, syscall.SIGKILL)
}
