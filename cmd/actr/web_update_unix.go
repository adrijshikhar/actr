//go:build !windows

package main

import (
	"fmt"
	"syscall"
)

// execProgram turns this process into program. The process number stays, so that
// launchd, systemd and "actr web stop" keep working.
func execProgram(program string, args, env []string) error {
	if err := syscall.Exec(program, args, env); err != nil {
		return fmt.Errorf("start the new version: %w", err)
	}
	return nil
}
