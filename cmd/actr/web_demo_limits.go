package main

import (
	"context"
	"sync"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/web"
)

// demoDeletedRuns is what the demo says a lower limit would delete.
const demoDeletedRuns = 39

type demoLimitsManager struct {
	mu     sync.Mutex
	limits web.RetentionLimits
}

func newDemoLimitsManager() web.LimitsManager {
	return &demoLimitsManager{limits: web.RetentionLimits{
		MaxRuns: config.DefaultMaxRuns, MaxLogMB: config.DefaultMaxDiskMBMultiRepo, MaxMetricDays: config.DefaultMaxTelemetryDays,
		MaxCacheGB: config.DefaultCacheMaxDiskMB / 1024,
	}}
}

func (m *demoLimitsManager) Limits(context.Context) (web.RetentionLimits, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.limits, nil
}

func (m *demoLimitsManager) Preview(_ context.Context, limits web.RetentionLimits) (int, error) {
	if err := validateLimits(limits); err != nil {
		return 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.previewLocked(limits), nil
}

func (m *demoLimitsManager) previewLocked(limits web.RetentionLimits) int {
	if limits.MaxRuns < m.limits.MaxRuns || limits.MaxLogMB < m.limits.MaxLogMB {
		return demoDeletedRuns
	}
	return 0
}

func (m *demoLimitsManager) Save(_ context.Context, history *web.RetentionLimits, cacheGB *int64) (web.SavedLimits, error) {
	if err := validateSave(history, cacheGB); err != nil {
		return web.SavedLimits{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if history == nil {
		m.limits.MaxCacheGB = *cacheGB
		return web.SavedLimits{RetentionLimits: m.limits}, nil
	}
	limits := *history
	deleted := m.previewLocked(limits)
	limits.MaxCacheGB = m.limits.MaxCacheGB
	if cacheGB != nil {
		limits.MaxCacheGB = *cacheGB
	}
	m.limits = limits
	return web.SavedLimits{RetentionLimits: limits, DeletedRuns: deleted}, nil
}
