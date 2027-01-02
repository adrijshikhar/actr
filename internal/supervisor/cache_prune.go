package supervisor

import (
	"context"
	"errors"
	"time"

	"github.com/adrijshikhar/actr/internal/cache"
	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
)

const defaultIdleMaintenanceInterval = 5 * time.Minute

// RunIdleMaintenance checks whether idle cache pruning is enabled with at least
// one threshold > 0, acquires the ResourceManager maintenance gate without
// blocking jobs, and runs cache.Prune before releasing the gate.
func (s *Supervisor) RunIdleMaintenance(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.RLock()
	cfg := s.cfg
	sockPath := s.sockPath
	resMgr := s.resMgr
	pruneFn := s.pruneCacheFn
	s.mu.RUnlock()

	if cfg == nil || resMgr == nil {
		return nil
	}

	baseDir := supervisorConfigBaseDir(cfg, sockPath)
	if !shouldRunIdleCachePrune(cfg, baseDir) {
		return nil
	}

	release, err := resMgr.BeginMaintenance()
	if errors.Is(err, ErrMaintenanceBusy) || errors.Is(err, ErrMaintenanceActive) {
		return nil
	}
	if err != nil {
		return err
	}
	defer release()

	if pruneFn == nil {
		pruneFn = cache.Prune
	}
	rep, err := pruneFn(ctx, cache.PruneOptions{
		ConfigDir: baseDir,
	})
	if err != nil {
		logger.Warn("supervisor: idle cache prune failed", "error", err)
		return err
	}
	if rep != nil && rep.TotalFreedBytes > 0 {
		logger.Info("supervisor: idle cache prune completed",
			"freedBytes", rep.TotalFreedBytes,
			"targets", len(rep.Targets),
		)
	}
	return nil
}

// triggerIdleMaintenance schedules RunIdleMaintenance on a non-blocking background
// goroutine guarded by a singleflight atomic flag.
func (s *Supervisor) triggerIdleMaintenance() {
	s.mu.RLock()
	running := s.running
	ctx := s.pollingCtx
	cfg := s.cfg
	sockPath := s.sockPath
	s.mu.RUnlock()

	if !running || ctx == nil || ctx.Err() != nil || cfg == nil {
		return
	}
	baseDir := supervisorConfigBaseDir(cfg, sockPath)
	if !shouldRunIdleCachePrune(cfg, baseDir) {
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

func shouldRunIdleCachePrune(cfg *config.SupervisorConfig, baseDir string) bool {
	if cfg == nil {
		return false
	}
	if globalResolved, err := config.ResolveCacheConfig(baseDir, cfg.Global.Cache); err == nil {
		if hasIdlePruneThreshold(globalResolved) {
			return true
		}
	}
	for _, repo := range cfg.Repos {
		if rc, err := config.ResolveRepoCacheConfig(baseDir, cfg.Global.Cache, repo.Cache); err == nil {
			if hasIdlePruneThreshold(rc) {
				return true
			}
		}
	}
	return false
}

func hasIdlePruneThreshold(rc config.ResolvedCacheConfig) bool {
	return rc.PruneOnIdle && (rc.MaxDiskMB > 0 || rc.MaxAgeDays > 0 || rc.MinFreeGB > 0)
}
