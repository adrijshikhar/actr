package supervisor

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/adrijshikhar/actr/internal/cache"
	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/storage"
)

const defaultIdleMaintenanceInterval = 5 * time.Minute

// RunIdleMaintenance reads the cache limits and the log limit, acquires the
// ResourceManager maintenance gate without blocking jobs, and executes maintenance
// before releasing the gate.
func (s *Supervisor) RunIdleMaintenance(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.RLock()
	baseDir := supervisorConfigBaseDir(s.cfg, s.sockPath)
	resMgr := s.resMgr
	pruneFn := s.pruneCacheFn
	s.mu.RUnlock()

	prune, maxLogBytes, readErr := maintenanceLimits(baseDir)
	if resMgr == nil || (!prune && maxLogBytes <= 0) {
		return readErr
	}

	release, err := resMgr.BeginMaintenance()
	if errors.Is(err, ErrMaintenanceBusy) || errors.Is(err, ErrMaintenanceActive) {
		return readErr
	}
	if err != nil {
		return err
	}
	defer release()

	var pruneErr, logErr error
	if prune {
		pruneErr = pruneIdleCaches(ctx, baseDir, pruneFn)
	}
	if maxLogBytes > 0 {
		logErr = rotateDaemonLog(baseDir, maxLogBytes)
	}
	return errors.Join(readErr, pruneErr, logErr)
}

// maintenanceLimits reads the settings anew, so that a change needs no restart.
func maintenanceLimits(baseDir string) (prune bool, maxLogBytes int64, err error) {
	cacheCfg, cacheErr := config.LoadCacheConfig(baseDir)
	if cacheErr != nil {
		logger.Warn("supervisor: cache settings not readable", "error", cacheErr)
		cacheErr = fmt.Errorf("load cache settings: %w", cacheErr)
	}
	retention, _, logErr := config.LoadRetention(baseDir)
	if logErr != nil {
		logger.Warn("supervisor: log limit not readable", "error", logErr)
		logErr = fmt.Errorf("load log limit: %w", logErr)
	}
	if mb := retention.MaxDaemonLogMB; mb != nil && *mb > 0 {
		maxLogBytes = *mb * 1024 * 1024
	}
	return cacheErr == nil && cacheCfg.HasLimit(), maxLogBytes, errors.Join(cacheErr, logErr)
}

func pruneIdleCaches(ctx context.Context, baseDir string, pruneFn func(context.Context, cache.PruneOptions) (*cache.PruneReport, error)) error {
	if pruneFn == nil {
		pruneFn = cache.Prune
	}
	rep, err := pruneFn(ctx, cache.PruneOptions{ConfigDir: baseDir})
	if err != nil {
		logger.Warn("supervisor: idle cache prune failed", "error", err)
		return fmt.Errorf("prune idle caches: %w", err)
	}
	if rep != nil && rep.TotalFreedBytes > 0 {
		logger.Info("supervisor: idle cache prune completed",
			"freedBytes", rep.TotalFreedBytes,
			"targets", len(rep.Targets),
		)
	}
	return nil
}

func rotateDaemonLog(baseDir string, maxBytes int64) error {
	logPath := service.DaemonLogPath(baseDir)
	rotated, freed, err := storage.RotateLogIfExceeds(logPath, maxBytes)
	if err != nil {
		logger.Warn("supervisor: daemon log rotation failed", "path", logPath, "error", err)
		return fmt.Errorf("rotate daemon log: %w", err)
	}
	if rotated {
		logger.Info("supervisor: rotated daemon log", "path", logPath, "freedBytes", freed)
	}
	return nil
}

// triggerIdleMaintenance schedules RunIdleMaintenance on a non-blocking background
// goroutine guarded by a singleflight atomic flag.
func (s *Supervisor) triggerIdleMaintenance() {
	s.mu.RLock()
	running := s.running
	ctx := s.pollingCtx
	s.mu.RUnlock()

	if !running || ctx == nil || ctx.Err() != nil {
		return
	}
	if !s.maintRunning.CompareAndSwap(false, true) {
		return
	}

	s.maintWg.Add(1)
	go func() {
		defer s.maintWg.Done()
		defer s.maintRunning.Store(false)
		_ = s.RunIdleMaintenance(ctx)
	}()
}
