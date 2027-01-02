package supervisor

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/adrijshikhar/actr/internal/cache"
	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/storage"
)

// MaintenanceInterval is how often the daemon cleans up when no job ends.
const MaintenanceInterval = 5 * time.Minute

type pruneFunc func(context.Context, cache.PruneOptions) (*cache.PruneReport, error)

// RunMaintenance reads the settings of baseDir, deletes caches above their limits and rotates the
// daemon log. hold keeps new jobs away while caches are renamed; nil means that no job can start.
func RunMaintenance(ctx context.Context, baseDir string, hold cache.Hold) error {
	return runMaintenance(ctx, baseDir, hold, cache.Prune)
}

func runMaintenance(ctx context.Context, baseDir string, hold cache.Hold, pruneFn pruneFunc) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	prune, maxLogBytes, readErr := maintenanceLimits(baseDir)
	var pruneErr, logErr error
	if prune {
		pruneErr = pruneCaches(ctx, baseDir, hold, pruneFn)
	}
	if maxLogBytes > 0 {
		logErr = rotateDaemonLog(baseDir, maxLogBytes)
	}
	return errors.Join(readErr, pruneErr, logErr)
}

// RunIdleMaintenance is RunMaintenance for the supervisor: it leaves the caches alone while a job
// runs, and holds the ResourceManager only for the renames, so that no job waits for the deletion.
func (s *Supervisor) RunIdleMaintenance(ctx context.Context) error {
	s.mu.RLock()
	baseDir := supervisorConfigBaseDir(s.cfg, s.sockPath)
	resMgr := s.resMgr
	pruneFn := s.pruneCacheFn
	s.mu.RUnlock()
	if pruneFn == nil {
		pruneFn = cache.Prune
	}

	return runMaintenance(ctx, baseDir, maintenanceHold(resMgr), func(ctx context.Context, opts cache.PruneOptions) (*cache.PruneReport, error) {
		if resMgr.busy() {
			return &cache.PruneReport{Skipped: true}, nil
		}
		return pruneFn(ctx, opts)
	})
}

func maintenanceHold(resMgr *ResourceManager) cache.Hold {
	return func(context.Context) (func(), error) {
		release, err := resMgr.BeginMaintenance()
		if errors.Is(err, ErrMaintenanceBusy) || errors.Is(err, ErrMaintenanceActive) {
			return nil, cache.ErrBusy
		}
		return release, err
	}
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

func pruneCaches(ctx context.Context, baseDir string, hold cache.Hold, pruneFn pruneFunc) error {
	rep, err := pruneFn(ctx, cache.PruneOptions{ConfigDir: baseDir, Hold: hold})
	// A failed pass can still have freed space.
	if rep != nil && rep.TotalFreedBytes > 0 {
		logger.Info("supervisor: cache prune freed space",
			"freedBytes", rep.TotalFreedBytes,
			"targets", len(rep.Targets),
		)
	}
	if err != nil {
		logger.Warn("supervisor: cache prune failed", "error", err)
		return fmt.Errorf("prune caches: %w", err)
	}
	return nil
}

func rotateDaemonLog(baseDir string, maxBytes int64) error {
	if runtime.GOOS == "android" {
		return nil // svlogd owns the log on Termux and rotates it itself
	}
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
