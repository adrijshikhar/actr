//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

var ErrAlreadyLocked = errors.New("process lock is already held by another instance")

type fileLock struct {
	f *os.File
}

func acquireFileLock(path string) (*fileLock, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, fmt.Errorf("open lock file %s: %w", path, err)
	}

	var overlapped windows.Overlapped
	flags := uint32(windows.LOCKFILE_EXCLUSIVE_LOCK | windows.LOCKFILE_FAIL_IMMEDIATELY)
	if err := windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &overlapped); err != nil {
		_ = f.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING) {
			return nil, ErrAlreadyLocked
		}
		return nil, fmt.Errorf("acquire lock on %s: %w", path, err)
	}
	return &fileLock{f: f}, nil
}

func (l *fileLock) Release() error {
	if l == nil || l.f == nil {
		return nil
	}
	defer func() {
		_ = l.f.Close()
		l.f = nil
	}()
	var overlapped windows.Overlapped
	if err := windows.UnlockFileEx(windows.Handle(l.f.Fd()), 0, 1, 0, &overlapped); err != nil {
		return fmt.Errorf("unlock file: %w", err)
	}
	return nil
}
