//go:build unix || darwin || linux

// Package filelock locks an open file between processes.
package filelock

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// Lock waits for an exclusive lock on the open file f.
func Lock(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err == nil {
			return nil
		}
		if !errors.Is(err, syscall.EINTR) {
			return fmt.Errorf("flock failed: %w", err)
		}
	}
}

// Unlock releases the lock taken by Lock.
func Unlock(f *os.File) error {
	return syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
}
