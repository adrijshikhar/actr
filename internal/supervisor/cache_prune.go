package supervisor

import (
	"context"
	"errors"
	"time"

	"github.com/adrijshikhar/actr/internal/cache"
	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/storage"
)

const defaultIdleMaintenanceInterval = 5 * time.Minute

type maintenancePolicy struct {
	baseDir     string
	pruneCache  bool
	maxLogBytes int64
}

func buildMaintenancePolicy(cfg *config.SupervisorConfig, sockPath string) maintenancePolicy {
	if cfg == nil {
		return maintenancePolicy{}
	}
	baseDir := supervisorConfigBaseDir(cfg, sockPath)
	return maintenancePolicy{
		baseDir:     baseDir,
		pruneCache:  shouldRunIdleCachePrune(cfg, baseDir),
		maxLogBytes: maxDaemonLogBytes(cfg),
	}
}

// RunIdleMaintenance checks whether idle cache pruning or daemon log rotation
// is enabled, acquires the ResourceManager maintenance gate without blocking jobs,
// and executes maintenance before releasing the gate.
func (s *Supervisor) RunIdleMaintenance(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.RLock()
	policy := s.maintPolicy
	resMgr := s.resMgr
	pruneFn := s.pruneCacheFn
	s.mu.RUnlock()

	if resMgr == nil || (!policy.pruneCache && policy.maxLogBytes <= 0) {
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

	var firstErr error
	if policy.pruneCache {
		if pruneFn == nil {
			pruneFn = cache.Prune
		}
		rep, err := pruneFn(ctx, cache.PruneOptions{
			ConfigDir: policy.baseDir,
		})
		if err != nil {
			logger.Warn("supervisor: idle cache prune failed", "error", err)
			firstErr = err
		} else if rep != nil && rep.TotalFreedBytes > 0 {
			logger.Info("supervisor: idle cache prune completed",
				"freedBytes", rep.TotalFreedBytes,
				"targets", len(rep.Targets),
			)
		}
	}

	if policy.maxLogBytes > 0 {
		logPath := service.DaemonLogPath(policy.baseDir)
		rotated, freed, err := storage.RotateLogIfExceeds(logPath, policy.maxLogBytes)
		if err != nil {
			logger.Warn("supervisor: daemon log rotation failed", "path", logPath, "error", err)
			if firstErr == nil {
				firstErr = err
			}
		} else if rotated {
			logger.Info("supervisor: rotated daemon log", "path", logPath, "freedBytes", freed)
		}
	}
	return firstErr
}

// triggerIdleMaintenance schedules RunIdleMaintenance on a non-blocking background
// goroutine guarded by a singleflight atomic flag.
func (s *Supervisor) triggerIdleMaintenance() {
	s.mu.RLock()
	running := s.running
	ctx := s.pollingCtx
	policy := s.maintPolicy
	s.mu.RUnlock()

	if !running || ctx == nil || ctx.Err() != nil {
		return
	}
	if !policy.pruneCache && policy.maxLogBytes <= 0 {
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

func maxDaemonLogBytes(cfg *config.SupervisorConfig) int64 {
	if cfg == nil || cfg.Global.Retention.MaxDaemonLogMB == nil || *cfg.Global.Retention.MaxDaemonLogMB <= 0 {
		return 0
	}
	return *cfg.Global.Retention.MaxDaemonLogMB * 1024 * 1024
}
