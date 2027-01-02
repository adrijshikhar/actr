package cache

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/web"
)

// ManagerOptions configures a web.CacheManager backed by internal/cache and daemon hold coordination.
type ManagerOptions struct {
	ConfigDir     string
	LogPath       string
	HistoryDBPath string
	SockPath      string
	DaemonClient  *monitor.Client
	DaemonLocked  func() (bool, error)
	HostGoEnv     func(string) string
	HoldTTL       time.Duration
	RenewInterval time.Duration
	CallTimeout   time.Duration
}

// Manager implements web.CacheManager with singleflight clean protection and daemon hold renewal.
type Manager struct {
	opts     ManagerOptions
	mu       sync.Mutex
	cleaning bool
}

var _ web.CacheManager = (*Manager)(nil)

// NewManager constructs a CacheManager for cfgDir and optional daemon monitor coordination.
func NewManager(opts ManagerOptions) *Manager {
	if opts.ConfigDir == "" {
		opts.ConfigDir = config.DefaultConfigDir()
	}
	if opts.LogPath == "" {
		opts.LogPath = service.DaemonLogPath(opts.ConfigDir)
	}
	if opts.HistoryDBPath == "" {
		opts.HistoryDBPath = filepath.Join(opts.ConfigDir, "history.db")
	}
	if opts.SockPath == "" {
		opts.SockPath = filepath.Join(opts.ConfigDir, "daemon.sock")
	}
	if opts.DaemonClient == nil && opts.SockPath != "" {
		opts.DaemonClient = monitor.NewClient(opts.SockPath)
	}
	return &Manager{opts: opts}
}

// Status measures runner cache, stale work dir, daemon log, and history db usage.
func (m *Manager) Status(ctx context.Context) (web.CacheStatus, error) {
	var running []*monitor.JobInfo
	if m.opts.DaemonClient != nil {
		timeout := m.opts.CallTimeout
		if timeout <= 0 {
			timeout = 2 * time.Second
		}
		snapCtx, cancel := context.WithTimeout(ctx, timeout)
		snap, err := m.opts.DaemonClient.GetSnapshot(snapCtx)
		cancel()
		if err == nil && snap != nil {
			running = snap.ActiveJobs
		}
	}

	rep, err := Status(ctx, StatusOptions{
		ConfigDir:     m.opts.ConfigDir,
		LogPath:       m.opts.LogPath,
		HistoryDBPath: m.opts.HistoryDBPath,
		RunningJobs:   running,
		HostGoEnv:     m.opts.HostGoEnv,
	})
	if err != nil {
		return web.CacheStatus{}, err
	}
	return toWebCacheStatus(rep), nil
}

// Clean cleans configured actr runner caches while holding and renewing the daemon job hold.
func (m *Manager) Clean(ctx context.Context, req web.CacheCleanRequest) (web.CacheCleanResult, error) {
	if err := validateCleanFilter(req); err != nil {
		return web.CacheCleanResult{}, fmt.Errorf("%w: %w", web.ErrCacheInvalidRequest, err)
	}

	m.mu.Lock()
	if m.cleaning {
		m.mu.Unlock()
		return web.CacheCleanResult{}, web.ErrCacheBusy
	}
	m.cleaning = true
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		m.cleaning = false
		m.mu.Unlock()
	}()

	if !req.DryRun && (m.opts.DaemonClient != nil || m.opts.SockPath != "") {
		release, err := monitor.AcquireDaemonHold(ctx, monitor.HoldOptions{
			SockPath:      m.opts.SockPath,
			Client:        m.opts.DaemonClient,
			HoldTTL:       m.opts.HoldTTL,
			RenewInterval: m.opts.RenewInterval,
			CallTimeout:   m.opts.CallTimeout,
			DaemonLocked:  m.opts.DaemonLocked,
		})
		if err != nil {
			if errors.Is(err, monitor.ErrDaemonBusy) {
				return web.CacheCleanResult{}, fmt.Errorf("%w: %w", web.ErrCacheJobsRunning, err)
			}
			if errors.Is(err, monitor.ErrDaemonLocked) || errors.Is(err, monitor.ErrDaemonUnknown) {
				return web.CacheCleanResult{}, fmt.Errorf("%w: %w", web.ErrCacheDaemonUnknown, err)
			}
			return web.CacheCleanResult{}, err
		}
		defer release()
	}

	rep, err := Clean(ctx, CleanOptions{
		ConfigDir:          m.opts.ConfigDir,
		DryRun:             req.DryRun,
		Repo:               req.Repo,
		Kind:               req.Kind,
		All:                req.All,
		IncludeHostGoCache: req.IncludeHostGoCache,
		HostGoEnv:          m.opts.HostGoEnv,
	})
	if err != nil {
		if isCleanValidationError(err) {
			return web.CacheCleanResult{}, fmt.Errorf("%w: %w", web.ErrCacheInvalidRequest, err)
		}
		return web.CacheCleanResult{}, err
	}
	return toWebCacheCleanResult(rep), nil
}

func validateCleanFilter(req web.CacheCleanRequest) error {
	kind := strings.TrimSpace(req.Kind)
	if kind != "" && !config.ValidCacheKind(kind) {
		return fmt.Errorf("invalid cache kind %q", req.Kind)
	}
	repo := strings.TrimSpace(req.Repo)
	if repo != "" {
		if err := config.ValidateRepoAlias(repo); err != nil {
			return err
		}
		if kind == config.CacheKindGoBuild || kind == config.CacheKindGoMod || kind == config.CacheKindNPM || kind == config.CacheKindPNPM {
			return fmt.Errorf("cache kind %q is global and cannot be scoped to repo %q", kind, repo)
		}
	}
	return nil
}

func isCleanValidationError(err error) bool {
	msg := err.Error()
	return strings.Contains(msg, "invalid cache kind") ||
		strings.Contains(msg, "invalid repo alias") ||
		strings.Contains(msg, "unknown repository alias") ||
		strings.Contains(msg, "cannot be scoped to --repo")
}

func toWebCacheStatus(r *StatusReport) web.CacheStatus {
	if r == nil {
		return web.CacheStatus{}
	}
	targets := make([]web.CacheTargetStatus, len(r.Targets))
	for i, t := range r.Targets {
		targets[i] = web.CacheTargetStatus{
			Kind:     t.Kind,
			Scope:    t.Scope,
			Repo:     t.Repo,
			Path:     t.Path,
			Exists:   t.Exists,
			Symlink:  t.Symlink,
			Bytes:    t.Bytes,
			Isolated: t.Isolated,
		}
	}
	var hints []web.CacheHostHint
	if len(r.HostHints) > 0 {
		hints = make([]web.CacheHostHint, len(r.HostHints))
		for i, h := range r.HostHints {
			hints[i] = web.CacheHostHint{
				Kind:   h.Kind,
				EnvVar: h.EnvVar,
				Path:   h.Path,
				Exists: h.Exists,
				Bytes:  h.Bytes,
			}
		}
	}
	return web.CacheStatus{
		ConfigDir:       r.ConfigDir,
		CacheDir:        r.CacheDir,
		MultiRepo:       r.MultiRepo,
		Isolate:         r.Isolate,
		Targets:         targets,
		TotalCacheBytes: r.TotalCacheBytes,
		StaleWorkDirs:   r.StaleWorkDirs,
		StaleWorkBytes:  r.StaleWorkBytes,
		DaemonLogPath:   r.DaemonLogPath,
		DaemonLogBytes:  r.DaemonLogBytes,
		HistoryDBPath:   r.HistoryDBPath,
		HistoryDBBytes:  r.HistoryDBBytes,
		HostHints:       hints,
	}
}

func toWebCacheCleanResult(r *CleanReport) web.CacheCleanResult {
	if r == nil {
		return web.CacheCleanResult{}
	}
	targets := make([]web.CacheCleanedTarget, len(r.Targets))
	for i, t := range r.Targets {
		targets[i] = web.CacheCleanedTarget{
			Kind:       t.Kind,
			Scope:      t.Scope,
			Repo:       t.Repo,
			Path:       t.Path,
			FreedBytes: t.FreedBytes,
			Deleted:    t.Deleted,
			DryRun:     t.DryRun,
		}
	}
	return web.CacheCleanResult{
		ConfigDir:       r.ConfigDir,
		CacheDir:        r.CacheDir,
		DryRun:          r.DryRun,
		Targets:         targets,
		TotalFreedBytes: r.TotalFreedBytes,
		HostGoCleaned:   r.HostGoCleaned,
		HostGoBytes:     r.HostGoBytes,
	}
}
