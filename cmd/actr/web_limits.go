package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
)

type limitsManager struct {
	mu     sync.Mutex // one save at a time
	cfgDir string
	store  *history.SQLiteStore
	daemon *monitor.Client
}

func newLimitsManager(cfgDir string, store *history.SQLiteStore, daemon *monitor.Client) web.LimitsManager {
	return &limitsManager{cfgDir: cfgDir, store: store, daemon: daemon}
}

func validateLimits(l web.RetentionLimits) error {
	if l.MaxRuns < 1 || l.MaxRuns > 10_000 || l.MaxLogMB < 1 || l.MaxLogMB > 1_000_000 ||
		l.MaxMetricDays < 1 || l.MaxMetricDays > 3650 {
		return web.ErrLimitsInvalid
	}
	return nil
}

// validateSave allows nil limits, which leave the history alone, only with a cache limit.
func validateSave(limits *web.RetentionLimits, cacheGB *int64) error {
	if limits != nil {
		return validateLimits(*limits)
	}
	if cacheGB == nil {
		return web.ErrLimitsInvalid
	}
	return nil
}

func (m *limitsManager) Limits(context.Context) (web.RetentionLimits, error) {
	retention, _, err := config.LoadRetention(m.cfgDir)
	if err != nil {
		return web.RetentionLimits{}, fmt.Errorf("load history limits: %w", err)
	}
	cacheGB, err := m.cacheGB()
	if err != nil {
		return web.RetentionLimits{}, err
	}
	return web.RetentionLimits{
		MaxRuns: retention.MaxRuns, MaxLogMB: retention.MaxDiskMB, MaxMetricDays: retention.MaxTelemetryDays,
		MaxCacheGB: cacheGB,
	}, nil
}

// cacheGB rounds the file's MB to whole GB; 0 means no limit, and a limit below 1 GB shows as 1.
func (m *limitsManager) cacheGB() (int64, error) {
	caches, err := config.LoadCacheConfig(m.cfgDir)
	if err != nil {
		return 0, fmt.Errorf("load cache limit: %w", err)
	}
	mb := caches.MaxDiskMB
	if mb == 0 {
		return 0, nil
	}
	return max(1, mb/1024+(mb%1024)/512), nil
}

func (m *limitsManager) Preview(_ context.Context, limits web.RetentionLimits) (int, error) {
	if err := validateLimits(limits); err != nil {
		return 0, err
	}
	count, err := m.store.PreviewPrune(limits.MaxRuns, limits.MaxLogMB*1024*1024)
	if err != nil {
		return 0, fmt.Errorf("preview history limits: %w", err)
	}
	return count, nil
}

func (m *limitsManager) Save(ctx context.Context, history *web.RetentionLimits, cacheGB *int64) (web.SavedLimits, error) {
	if err := validateSave(history, cacheGB); err != nil {
		return web.SavedLimits{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	// The cache limit first: once the history limits are written, nothing may return before the daemon knows them.
	// The daemon reads this one when it cleans up, so there is nothing to tell it.
	if cacheGB != nil {
		if err := config.SaveCacheLimit(m.cfgDir, *cacheGB*1024); err != nil {
			return web.SavedLimits{}, fmt.Errorf("save cache limit: %w", err)
		}
	}
	if history == nil {
		limits, err := m.Limits(ctx)
		return web.SavedLimits{RetentionLimits: limits}, err
	}
	limits := *history
	var err error
	if limits.MaxCacheGB, err = m.cacheGB(); err != nil {
		return web.SavedLimits{}, err
	}
	if err := config.SaveRetention(m.cfgDir, limits.MaxRuns, limits.MaxLogMB, limits.MaxMetricDays); err != nil {
		return web.SavedLimits{}, fmt.Errorf("save history limits: %w", err)
	}
	saved := web.SavedLimits{RetentionLimits: limits, RestartNeeded: m.tellDaemon(ctx, limits)}

	// The limits apply from here on, so a failure below is not a failed save.
	deleted, err := m.prune(limits)
	saved.DeletedRuns = deleted
	if err != nil {
		logger.Error("history limits are saved, old history was not deleted", "error", err)
		saved.PruneFailed = true
	}
	return saved, nil
}

func (m *limitsManager) prune(limits web.RetentionLimits) (int, error) {
	deleted, err := m.store.Prune(limits.MaxRuns, limits.MaxLogMB*1024*1024)
	if err != nil {
		return deleted, fmt.Errorf("delete old runs: %w", err)
	}
	retention, _, err := config.LoadRetention(m.cfgDir)
	if err != nil {
		return deleted, fmt.Errorf("load saved history limits: %w", err)
	}
	rows := defaultMaxTelemetryRows
	if retention.MaxTelemetryRows > 0 {
		rows = retention.MaxTelemetryRows
	}
	if _, err := m.store.PruneTelemetry(rows, time.Duration(limits.MaxMetricDays)*24*time.Hour); err != nil {
		return deleted, fmt.Errorf("delete old metrics: %w", err)
	}
	return deleted, nil
}

// tellDaemon reports whether a daemon runs that did not take the new limits.
func (m *limitsManager) tellDaemon(ctx context.Context, limits web.RetentionLimits) bool {
	// The file is already written: a closed browser tab must not keep the daemon on old limits.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	err := m.daemon.SetRetention(ctx, monitor.RetentionLimits{
		MaxRuns: limits.MaxRuns, MaxDiskBytes: limits.MaxLogMB * 1024 * 1024, MaxTelemetryDays: limits.MaxMetricDays,
	})
	if err == nil || errors.Is(err, monitor.ErrNoDaemon) {
		return false
	}
	logger.Warn("the daemon did not take the new history limits", "error", err)
	return true
}
