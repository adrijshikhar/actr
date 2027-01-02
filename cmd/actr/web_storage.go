package main

import (
	"context"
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
		CacheSize:    func(ctx context.Context) (int64, error) { return buildCacheSize(ctx, cfgDir) },
		CleanCaches:  func(ctx context.Context) (int64, int, error) { return cleanBuildCaches(ctx, cfgDir) },
	})
}

func buildCacheSize(ctx context.Context, cfgDir string) (int64, error) {
	report, err := cache.Clean(ctx, cache.CleanOptions{ConfigDir: cfgDir, DryRun: true})
	if report == nil {
		return 0, err
	}
	return report.TotalFreedBytes, err
}

// cleanBuildCaches does what `actr cache clean` does, with the same hold.
func cleanBuildCaches(ctx context.Context, cfgDir string) (freed int64, failed int, err error) {
	report, err := cache.Clean(ctx, cache.CleanOptions{ConfigDir: cfgDir, Hold: cacheCleanHold(cfgDir)})
	if errors.Is(err, cache.ErrBusy) {
		return 0, 0, fmt.Errorf("%w: %w", web.ErrStorageJobsRunning, err)
	}
	if report == nil {
		return 0, 0, err
	}
	for _, target := range report.Targets {
		if !target.Deleted {
			failed++
		}
	}
	return report.TotalFreedBytes, failed, err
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
