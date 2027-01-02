package storage

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// BackupLog is the name of the one old log; without a log there is none.
func BackupLog(logPath string) string {
	if logPath == "" {
		return ""
	}
	return logPath + ".1"
}

// RotateLogIfExceeds rotates logPath when its regular file size exceeds maxBytes.
// Under launchd, StandardOutPath/StandardErrorPath holds an open fd to logPath, so
// its newest maxBytes are copied atomically to "<logPath>.1" (single backup, overwriting
// any previous .1) and logPath is truncated in-place so the inode stays intact.
func RotateLogIfExceeds(logPath string, maxBytes int64) (rotated bool, freedBytes int64, err error) {
	if maxBytes <= 0 || strings.TrimSpace(logPath) == "" {
		return false, 0, nil
	}

	info, err := os.Lstat(logPath)
	if errors.Is(err, fs.ErrNotExist) {
		return false, 0, nil
	}
	if err != nil {
		return false, 0, fmt.Errorf("stat log %q: %w", logPath, err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return false, 0, nil
	}

	size := info.Size()
	if size <= maxBytes {
		return false, 0, nil
	}

	backupPath := BackupLog(logPath)
	if bInfo, bErr := os.Lstat(backupPath); bErr == nil {
		if bInfo.Mode()&os.ModeSymlink != 0 {
			return false, 0, fmt.Errorf("refusing symlink backup target %q", backupPath)
		}
	} else if !errors.Is(bErr, fs.ErrNotExist) {
		return false, 0, fmt.Errorf("stat backup log %q: %w", backupPath, bErr)
	}

	if err := copyEndAtomic(logPath, backupPath, maxBytes, 0o600); err != nil {
		return false, 0, fmt.Errorf("copy log to backup %q: %w", backupPath, err)
	}

	if err := os.Truncate(logPath, 0); err != nil {
		return false, 0, fmt.Errorf("truncate log %q: %w", logPath, err)
	}
	return true, size, nil
}

// copyEndAtomic copies the last n bytes: a log that grew for months must not need its size again.
func copyEndAtomic(srcPath, dstPath string, n int64, mode os.FileMode) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	if _, err := src.Seek(-n, io.SeekEnd); err != nil {
		return err
	}

	dir := filepath.Dir(dstPath)
	tmp, err := os.CreateTemp(dir, ".rotate-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	closed := false
	cleanup := true
	defer func() {
		if cleanup {
			if !closed {
				_ = tmp.Close()
			}
			_ = os.Remove(tmpName)
		}
	}()

	if err := tmp.Chmod(mode); err != nil {
		return err
	}
	if _, err := io.Copy(tmp, src); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	closed = true

	if err := os.Rename(tmpName, dstPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}
