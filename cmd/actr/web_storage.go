package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/adrijshikhar/actr/internal/cache"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/storage"
	"github.com/adrijshikhar/actr/internal/web"
)

func newCacheManager(cfgDir string, daemon *monitor.Client) web.CacheManager {
	return cache.NewManager(cache.ManagerOptions{
		ConfigDir:    cfgDir,
		LogPath:      service.DaemonLogPath(cfgDir),
		SockPath:     filepath.Join(cfgDir, "daemon.sock"),
		DaemonClient: daemon,
		DaemonLocked: func() (bool, error) { return daemonLocked(cfgDir) },
	})
}

func newStorageManager(cfgDir string, daemon *monitor.Client) web.StorageManager {
	home, err := os.UserHomeDir()
	if err != nil {
		logger.Warn("storage page not available", "error", err)
		return nil
	}
	return storage.New(storage.Options{
		ConfigDir:    cfgDir,
		LogPath:      service.DaemonLogPath(cfgDir),
		HomeDir:      home,
		Snapshot:     daemon.GetSnapshot,
		DaemonLocked: func() (bool, error) { return daemonLocked(cfgDir) },
	})
}

// daemonLocked takes the daemon's lock for a moment to see whether a daemon holds it.
func daemonLocked(cfgDir string) (bool, error) {
	lock, err := acquireFileLock(filepath.Join(cfgDir, "daemon.lock"))
	switch {
	case errors.Is(err, ErrAlreadyLocked):
		return true, nil
	case errors.Is(err, fs.ErrNotExist): // no config dir, so no daemon
		return false, nil
	case err != nil:
		return false, err
	}
	if err := lock.Release(); err != nil {
		return false, fmt.Errorf("release daemon lock: %w", err)
	}
	return false, nil
}
