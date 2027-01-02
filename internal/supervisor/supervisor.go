package supervisor

import (
	"context"
	"fmt"
	"path/filepath"
	"reflect"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adrijshikhar/actr/internal/cache"
	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/power"
	"github.com/adrijshikhar/actr/internal/runnerlog"
	"github.com/adrijshikhar/actr/internal/telemetry"
)

// Supervisor manages multi-tenant repository workers, global resource governance,
// IPC monitor server lifecycle, and dynamic configuration hot-reloading.
type Supervisor struct {
	mu                sync.RWMutex
	reloadMu          sync.Mutex
	cfg               *config.SupervisorConfig
	maintPolicy       maintenancePolicy
	sockPath          string
	resMgr            *ResourceManager
	monServer         *monitor.Server
	tracer            *telemetry.Manager
	powerMgr          *power.Manager
	runnerEvents      *runnerlog.Recorder
	workers           map[string]*RepoWorker
	pollingCtx        context.Context
	pollingCancel     context.CancelFunc
	jobCtx            context.Context
	drainWg           sync.WaitGroup
	statusWg          sync.WaitGroup
	maintWg           sync.WaitGroup
	maintRunning      atomic.Bool
	idleMaintInterval time.Duration
	pruneCacheFn      func(context.Context, cache.PruneOptions) (*cache.PruneReport, error)
	running           bool
}

// NewSupervisor constructs a new multi-tenant Supervisor.
func NewSupervisor(cfg *config.SupervisorConfig, sockPath string) (*Supervisor, error) {
	if cfg == nil {
		return nil, fmt.Errorf("supervisor config cannot be nil")
	}

	resMgr, err := NewResourceManager(cfg.Global.MaxConcurrentJobs)
	if err != nil {
		return nil, fmt.Errorf("create resource manager: %w", err)
	}

	var monServer *monitor.Server
	if sockPath != "" {
		monServer = monitor.NewServer(sockPath, "actr • multi-repo")
	}

	powerMgr := power.NewManager()

	baseDir := supervisorConfigBaseDir(cfg, sockPath)
	workers := make(map[string]*RepoWorker, len(cfg.Repos))
	for alias, repoCfg := range cfg.Repos {
		cacheCfg, err := config.ResolveRepoCacheConfig(baseDir, cfg.Global.Cache, repoCfg.Cache)
		if err != nil {
			for _, created := range workers {
				_ = created.Close()
			}
			_ = powerMgr.Close()
			return nil, fmt.Errorf("resolve cache config for %q: %w", alias, err)
		}
		w, err := NewRepoWorker(alias, repoCfg, resMgr, monServer)
		if err != nil {
			for _, created := range workers {
				_ = created.Close()
			}
			_ = powerMgr.Close()
			return nil, fmt.Errorf("create worker for %q: %w", alias, err)
		}
		w.WithPowerManager(powerMgr).WithCacheConfig(cacheCfg)
		workers[alias] = w
	}

	sup := &Supervisor{
		cfg:               cfg,
		maintPolicy:       buildMaintenancePolicy(cfg, sockPath),
		sockPath:          sockPath,
		resMgr:            resMgr,
		monServer:         monServer,
		powerMgr:          powerMgr,
		workers:           workers,
		idleMaintInterval: defaultIdleMaintenanceInterval,
	}
	for _, w := range workers {
		w.SetOnJobDone(sup.triggerIdleMaintenance)
	}
	sup.updateMonitorStatus()
	return sup, nil
}

// WithTracer attaches a shared OpenTelemetry Manager to the Supervisor and propagates it to all workers.
func (s *Supervisor) WithTracer(tm *telemetry.Manager) *Supervisor {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tracer = tm
	for _, w := range s.workers {
		w.WithTracer(tm)
	}
	return s
}

// ResourceManager returns the global resource governance manager.
func (s *Supervisor) ResourceManager() *ResourceManager {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.resMgr
}

// MonitorServer returns the IPC monitor server, if configured.
func (s *Supervisor) MonitorServer() *monitor.Server {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.monServer
}

// Workers returns a shallow copy of the active repository workers.
func (s *Supervisor) Workers() map[string]*RepoWorker {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := make(map[string]*RepoWorker, len(s.workers))
	for k, v := range s.workers {
		res[k] = v
	}
	return res
}

// Config returns the current supervisor configuration.
func (s *Supervisor) Config() *config.SupervisorConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg
}

// Start boots the IPC monitor server and repository workers, awaiting context cancellation
// and performing an orderly, graceful drain before returning.
func (s *Supervisor) Start(ctx context.Context) error {
	// Leave time for the monitor, runner log, and telemetry to flush.
	return s.start(ctx, 10*time.Second, workerWindDownTimeout)
}

func (s *Supervisor) start(ctx context.Context, drainTimeout, windDownTimeout time.Duration) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return fmt.Errorf("supervisor is already running")
	}
	s.running = true

	jobCtx, jobCancel := engine.WithDaemonJobContext(ctx)
	defer jobCancel(nil)
	s.jobCtx = jobCtx

	pollingCtx, pollingCancel := context.WithCancel(ctx)
	defer pollingCancel()
	s.pollingCtx = pollingCtx
	s.pollingCancel = pollingCancel

	if s.monServer != nil {
		if err := s.monServer.Start(); err != nil {
			logger.Error("failed to start monitor server", "error", err)
			s.monServer = nil
			for _, w := range s.workers {
				w.SetMonitorServer(nil)
			}
		}
	}

	for alias, w := range s.workers {
		if err := w.Start(jobCtx, pollingCtx); err != nil {
			logger.Error("failed to start worker", "repo", alias, "error", err)
			w.runnerEvents.RunnerError(w.runnerName(), err)
		}
	}
	s.mu.Unlock()

	s.updateMonitorStatus()

	s.statusWg.Add(1)
	go func() {
		defer s.statusWg.Done()
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()

		maintInterval := s.idleMaintInterval
		if maintInterval <= 0 {
			maintInterval = defaultIdleMaintenanceInterval
		}
		maintTicker := time.NewTicker(maintInterval)
		defer maintTicker.Stop()

		for {
			select {
			case <-pollingCtx.Done():
				return
			case <-ticker.C:
				s.updateMonitorStatus()
			case <-maintTicker.C:
				s.triggerIdleMaintenance()
			}
		}
	}()

	<-pollingCtx.Done()

	s.shutdownWorkers(ctx, jobCancel, drainTimeout, windDownTimeout)

	s.statusWg.Wait()
	s.maintWg.Wait()

	// 4. Stop monitor server
	s.mu.RLock()
	monServer := s.monServer
	powerMgr := s.powerMgr
	s.mu.RUnlock()
	if monServer != nil {
		_ = monServer.Stop()
	}
	if powerMgr != nil {
		_ = powerMgr.Close()
	}

	s.mu.Lock()
	s.running = false
	s.mu.Unlock()

	return nil
}

// Stop initiates graceful shutdown of the supervisor.
func (s *Supervisor) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running || s.pollingCancel == nil {
		return nil
	}
	s.pollingCancel()
	return nil
}

// Reload dynamically updates the supervisor configuration: adjusting global concurrency,
// starting workers for added/modified repositories, and gracefully draining removed/replaced workers.
func (s *Supervisor) Reload(newCfg *config.SupervisorConfig) error {
	if newCfg == nil {
		return fmt.Errorf("nil config on reload")
	}

	s.reloadMu.Lock()
	defer s.reloadMu.Unlock()

	s.mu.Lock()
	if s.running && s.pollingCtx != nil && s.pollingCtx.Err() != nil {
		s.mu.Unlock()
		return fmt.Errorf("cannot reload supervisor while shutting down")
	}

	baseDir := supervisorConfigBaseDir(newCfg, s.sockPath)
	newMaintPolicy := buildMaintenancePolicy(newCfg, s.sockPath)
	resolvedCaches := make(map[string]config.ResolvedCacheConfig, len(newCfg.Repos))
	for alias, repoCfg := range newCfg.Repos {
		cc, err := config.ResolveRepoCacheConfig(baseDir, newCfg.Global.Cache, repoCfg.Cache)
		if err != nil {
			s.mu.Unlock()
			return fmt.Errorf("resolve cache config for repo %q: %w", alias, err)
		}
		resolvedCaches[alias] = cc
	}

	// Pre-instantiate workers for added or modified repositories to fail early before mutations
	replacementWorkers := make(map[string]*RepoWorker)
	for alias, repoCfg := range newCfg.Repos {
		existing, exists := s.workers[alias]
		if !exists || !reflect.DeepEqual(existing.repoCfg, repoCfg) {
			w, err := NewRepoWorker(alias, repoCfg, s.resMgr, s.monServer)
			if err != nil {
				for _, rw := range replacementWorkers {
					_ = rw.Close()
				}
				s.mu.Unlock()
				return fmt.Errorf("create worker for repo %q: %w", alias, err)
			}
			if s.tracer != nil {
				w.WithTracer(s.tracer)
			}
			if s.powerMgr != nil {
				w.WithPowerManager(s.powerMgr)
			}
			w.WithCacheConfig(resolvedCaches[alias])
			w.runnerEvents = s.runnerEvents
			w.SetOnJobDone(s.triggerIdleMaintenance)
			replacementWorkers[alias] = w
		}
	}

	if err := s.resMgr.Resize(newCfg.Global.MaxConcurrentJobs); err != nil {
		for _, rw := range replacementWorkers {
			_ = rw.Close()
		}
		s.mu.Unlock()
		return fmt.Errorf("resize resource manager: %w", err)
	}

	// Collect removed and replaced workers for drain
	var workersToRemove []*RepoWorker
	var replacedOldWorkers []*RepoWorker
	for alias, w := range s.workers {
		if _, exists := newCfg.Repos[alias]; !exists {
			workersToRemove = append(workersToRemove, w)
			delete(s.workers, alias)
		} else if _, replaced := replacementWorkers[alias]; replaced {
			replacedOldWorkers = append(replacedOldWorkers, w)
			delete(s.workers, alias)
		}
	}

	isRunning := s.running
	baseJobCtx := s.jobCtx
	// Register all detached workers on drainWg before releasing s.mu so Start()
	// cannot finish shutdown or exit before Reload drains or closes them.
	if isRunning {
		detachedCount := len(replacedOldWorkers) + len(workersToRemove)
		if detachedCount > 0 {
			s.drainWg.Add(detachedCount)
		}
	}
	s.mu.Unlock()

	drainParentCtx := context.Background()
	if baseJobCtx != nil {
		drainParentCtx = baseJobCtx
	}
	drainAndCloseWorker := func(worker *RepoWorker, label string) {
		defer s.drainWg.Done()
		drainCtx, drainCancel := context.WithTimeout(drainParentCtx, 30*time.Second)
		defer drainCancel()
		if err := worker.Stop(drainCtx); err != nil {
			logger.Warn("failed to cleanly stop "+label+" worker", "repo", worker.repoAlias, "error", err)
			if engine.IsDaemonShutdown(drainCtx) {
				windDownCtx, cancel := context.WithTimeout(context.WithoutCancel(drainCtx), workerWindDownTimeout)
				defer cancel()
				worker.waitForShutdown(windDownCtx)
			}
		}
		if err := worker.Close(); err != nil {
			logger.Warn("failed to close "+label+" worker resources", "repo", worker.repoAlias, "error", err)
		}
	}

	// For replaced workers, stop the old worker without holding s.mu before starting the replacement worker on the same repo
	if isRunning && len(replacedOldWorkers) > 0 {
		for _, oldWorker := range replacedOldWorkers {
			drainAndCloseWorker(oldWorker, "replaced")
		}
	} else {
		for _, oldWorker := range replacedOldWorkers {
			_ = oldWorker.Close()
		}
	}

	s.mu.Lock()
	if s.running && s.pollingCtx != nil && s.pollingCtx.Err() != nil {
		for _, rw := range replacementWorkers {
			_ = rw.Close()
		}
		s.mu.Unlock()
		if isRunning && len(workersToRemove) > 0 {
			for _, w := range workersToRemove {
				go drainAndCloseWorker(w, "removed")
			}
		} else {
			for _, w := range workersToRemove {
				_ = w.Close()
			}
		}
		return fmt.Errorf("cannot reload supervisor while shutting down")
	}

	// Apply added and replacement workers
	for alias, w := range replacementWorkers {
		s.workers[alias] = w
		if s.running {
			if err := w.Start(s.jobCtx, s.pollingCtx); err != nil {
				logger.Error("failed to start worker", "repo", alias, "error", err)
				w.runnerEvents.RunnerError(w.runnerName(), err)
			}
		}
	}
	for alias, w := range s.workers {
		if _, replaced := replacementWorkers[alias]; !replaced {
			w.WithCacheConfig(resolvedCaches[alias])
		}
	}

	s.cfg = newCfg
	s.maintPolicy = newMaintPolicy
	s.mu.Unlock()

	// Drain removed workers concurrently, tracked by drainWg so Start cannot exit prematurely
	if isRunning && len(workersToRemove) > 0 {
		for _, w := range workersToRemove {
			go drainAndCloseWorker(w, "removed")
		}
	} else {
		for _, w := range workersToRemove {
			_ = w.Close()
		}
	}

	s.updateMonitorStatus()
	logger.Info("supervisor configuration reloaded", "maxConcurrentJobs", newCfg.Global.MaxConcurrentJobs)
	s.runnerEvents.Info("daemon", fmt.Sprintf("Settings loaded again: at most %d jobs at once", newCfg.Global.MaxConcurrentJobs))
	return nil
}

// updateMonitorStatus syncs the current global and per-repo capacity into the MonitorServer.
func (s *Supervisor) updateMonitorStatus() {
	s.mu.RLock()
	monServer := s.monServer
	if monServer == nil {
		s.mu.RUnlock()
		return
	}
	globalMax := s.resMgr.MaxConcurrentJobs()
	globalActive := s.resMgr.ActiveCount()
	slots := make([]*monitor.RepoSlotInfo, 0, len(s.workers))
	for alias, w := range s.workers {
		maxJ := w.repoCfg.MaxConcurrentJobs
		if maxJ <= 0 {
			maxJ = 1
		}
		activeJ := w.ActiveJobs()
		status := "idle"
		if activeJ > 0 {
			status = "busy"
		}
		slots = append(slots, &monitor.RepoSlotInfo{
			Alias:      alias,
			MaxJobs:    maxJ,
			ActiveJobs: activeJ,
			Status:     status,
			Driver:     w.repoCfg.Driver,
		})
	}
	s.mu.RUnlock()

	monServer.SetSupervisorStatus(&monitor.SupervisorStatus{
		GlobalMaxJobs: globalMax,
		GlobalActive:  globalActive,
		RepoSlots:     slots,
	})
}

func supervisorConfigBaseDir(cfg *config.SupervisorConfig, sockPath string) string {
	if cfg != nil && cfg.ConfigDir != "" {
		return cfg.ConfigDir
	}
	if sockPath != "" {
		return filepath.Dir(sockPath)
	}
	return config.DefaultConfigDir()
}
