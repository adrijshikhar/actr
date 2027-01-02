package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestLimits(t *testing.T) (dir string, manager web.LimitsManager, store *history.SQLiteStore) {
	t.Helper()
	dir, err := os.MkdirTemp("", "lim")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	store, err = history.NewSQLiteStore(filepath.Join(dir, "history.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	for i := range 4 {
		started := time.Now().UTC().Add(time.Duration(i-10) * time.Minute)
		require.NoError(t, store.RecordRun(&monitor.RunMetadata{
			ID: fmt.Sprintf("r%d", i), Status: monitor.StatusSuccess, StartedAt: started, EndedAt: started.Add(time.Second),
		}))
	}
	return dir, newLimitsManager(dir, store, monitor.NewClient(filepath.Join(dir, "daemon.sock"))), store
}

func TestLimitsManagerSaveWithoutDaemon(t *testing.T) {
	dir, manager, _ := newTestLimits(t)
	limits, err := manager.Limits(t.Context())
	require.NoError(t, err)
	assert.Equal(t, web.RetentionLimits{MaxRuns: 50, MaxLogMB: 200, MaxMetricDays: 30}, limits)

	want := web.RetentionLimits{MaxRuns: 1, MaxLogMB: 10, MaxMetricDays: 5}
	preview, err := manager.Preview(t.Context(), want)
	require.NoError(t, err)
	assert.Equal(t, 3, preview)
	assert.NoFileExists(t, filepath.Join(dir, "config.yaml"))

	saved, err := manager.Save(t.Context(), &want, nil)
	require.NoError(t, err)
	assert.Equal(t, web.SavedLimits{RetentionLimits: want, DeletedRuns: 3}, saved)
	limits, err = manager.Limits(t.Context())
	require.NoError(t, err)
	assert.Equal(t, want, limits)
}

func TestLimitsManagerSaveTellsDaemon(t *testing.T) {
	dir, manager, _ := newTestLimits(t)
	server := monitor.NewServer(filepath.Join(dir, "daemon.sock"), "test")
	require.NoError(t, server.Start())
	t.Cleanup(func() { _ = server.Stop() })

	saved, err := manager.Save(t.Context(), &web.RetentionLimits{MaxRuns: 2, MaxLogMB: 10, MaxMetricDays: 5}, nil)
	require.NoError(t, err)
	assert.False(t, saved.RestartNeeded)
	assert.Equal(t, 2, saved.DeletedRuns)
}

func TestLimitsManagerBrokenFileDeletesNothing(t *testing.T) {
	dir, manager, store := newTestLimits(t)
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("retention: [\n"), 0o600))
	_, err := manager.Save(t.Context(), &web.RetentionLimits{MaxRuns: 1, MaxLogMB: 1, MaxMetricDays: 1}, nil)
	require.Error(t, err)
	runs, err := store.ListRuns(0)
	require.NoError(t, err)
	assert.Len(t, runs, 4)
}

func TestLimitsRange(t *testing.T) {
	_, manager, store := newTestLimits(t)
	limits := func(runs int, mb int64, days int) web.RetentionLimits {
		return web.RetentionLimits{MaxRuns: runs, MaxLogMB: mb, MaxMetricDays: days}
	}
	for _, bad := range []web.RetentionLimits{
		limits(0, 1, 1), limits(10001, 1, 1), limits(1, 0, 1), limits(1, 1000001, 1),
		limits(1, 1, 0), limits(1, 1, 3651), limits(-1, -1, -1),
	} {
		for name, m := range map[string]web.LimitsManager{"real": manager, "demo": newDemoLimitsManager()} {
			_, err := m.Save(t.Context(), &bad, nil)
			assert.ErrorIs(t, err, web.ErrLimitsInvalid, "%s %v", name, bad)
			_, err = m.Preview(t.Context(), bad)
			assert.ErrorIs(t, err, web.ErrLimitsInvalid, "%s %v", name, bad)
		}
	}
	runs, err := store.ListRuns(0)
	require.NoError(t, err)
	assert.Len(t, runs, 4)
}

func TestDemoLimits(t *testing.T) {
	manager := newDemoLimitsManager()
	limits, err := manager.Limits(t.Context())
	require.NoError(t, err)
	same, err := manager.Preview(t.Context(), limits)
	require.NoError(t, err)
	assert.Zero(t, same)
	limits.MaxRuns = 10
	saved, err := manager.Save(t.Context(), &limits, nil)
	require.NoError(t, err)
	assert.Equal(t, 39, saved.DeletedRuns)
	now, err := manager.Limits(t.Context())
	require.NoError(t, err)
	assert.Equal(t, limits, now)
}

func TestLimitsManagerSaveReportsFailedPrune(t *testing.T) {
	_, manager, store := newTestLimits(t)
	require.NoError(t, store.Close())
	want := web.RetentionLimits{MaxRuns: 1, MaxLogMB: 10, MaxMetricDays: 5}
	saved, err := manager.Save(t.Context(), &want, nil)
	require.NoError(t, err)
	assert.True(t, saved.PruneFailed)
	limits, err := manager.Limits(t.Context())
	require.NoError(t, err)
	assert.Equal(t, want, limits)
}

func TestLimitsManagerCacheLimit(t *testing.T) {
	dir, manager, _ := newTestLimits(t)
	path := filepath.Join(dir, "config.yaml")
	for name, tc := range map[string]struct{ mb, gb int64 }{
		"none": {0, 0}, "tiny is 1": {1, 1}, "rounded down": {1535, 1}, "rounded up": {1536, 2}, "whole": {20480, 20},
	} {
		require.NoError(t, os.WriteFile(path, []byte(fmt.Sprintf("cache:\n  max_disk_mb: %d\n", tc.mb)), 0o600))
		limits, err := manager.Limits(t.Context())
		require.NoError(t, err)
		assert.Equal(t, tc.gb, limits.MaxCacheGB, name)
	}

	// Left out, the file keeps its MB value although the page shows it rounded.
	require.NoError(t, os.WriteFile(path, []byte("cache:\n  max_disk_mb: 1500\n"), 0o600))
	limits, err := manager.Limits(t.Context())
	require.NoError(t, err)
	var removed, seven int64 = 0, 7
	for _, step := range []struct {
		save   *int64
		gb, mb int64
	}{{nil, 1, 1500}, {&seven, 7, 7168}, {&removed, 0, 0}} {
		saved, err := manager.Save(t.Context(), &limits, step.save)
		require.NoError(t, err)
		assert.Equal(t, step.gb, saved.MaxCacheGB)
		caches, err := config.LoadCacheConfig(dir)
		require.NoError(t, err)
		assert.Equal(t, step.mb, caches.MaxDiskMB)
	}
}

func putLimits(manager web.LimitsManager, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("PUT", "http://localhost/api/storage/limits", strings.NewReader(body))
	response := httptest.NewRecorder()
	web.NewServer(web.ServerConfig{Limits: manager}).ServeHTTP(response, req)
	return response
}

func TestLimitsSaveCacheLimitOnly(t *testing.T) {
	dir, real, store := newTestLimits(t)
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("retention:\n  max_runs: 2\n  max_disk_mb: 300\n  max_telemetry_days: 9\n"), 0o600))
	// A daemon that does not answer shows whether it was told: restart_needed would be true.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "daemon.sock"), nil, 0o600))
	for name, tc := range map[string]struct {
		manager web.LimitsManager
		answer  string
	}{
		"real": {real, `{"max_runs":2,"max_log_mb":300,"max_metric_days":9,"max_cache_gb":5,"deleted_runs":0,"restart_needed":false}`},
		"demo": {newDemoLimitsManager(), `{"max_runs":50,"max_log_mb":500,"max_metric_days":30,"max_cache_gb":5,"deleted_runs":0,"restart_needed":false}`},
	} {
		response := putLimits(tc.manager, `{"max_cache_gb":5}`)
		require.Equal(t, http.StatusOK, response.Code, "%s %s", name, response.Body.String())
		assert.JSONEq(t, tc.answer, response.Body.String(), name)
		for _, body := range []string{
			`{}`, `{"max_runs":5}`, `{"max_runs":5,"max_log_mb":6,"max_cache_gb":5}`,
			`{"max_runs":0,"max_log_mb":0,"max_metric_days":0,"max_cache_gb":5}`,
		} {
			assert.Equal(t, http.StatusBadRequest, putLimits(tc.manager, body).Code, "%s %s", name, body)
		}
	}
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "max_runs: 2")
	assert.Contains(t, string(data), "max_disk_mb: 5120")
	runs, err := store.ListRuns(0)
	require.NoError(t, err)
	assert.Len(t, runs, 4)
}

func TestLimitsManagerFailedCacheLimitChangesNothing(t *testing.T) {
	dir, manager, store := newTestLimits(t)
	path := filepath.Join(dir, "config.yaml")
	const file = "x-shared: &shared\n  max_disk_mb: 1024\ncache: *shared\nretention:\n  max_runs: 50\n"
	require.NoError(t, os.WriteFile(path, []byte(file), 0o600))
	gb := int64(5)
	_, err := manager.Save(t.Context(), &web.RetentionLimits{MaxRuns: 1, MaxLogMB: 10, MaxMetricDays: 5}, &gb)
	require.ErrorContains(t, err, "save cache limit")
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, file, string(data))
	runs, err := store.ListRuns(0)
	require.NoError(t, err)
	assert.Len(t, runs, 4)
}
