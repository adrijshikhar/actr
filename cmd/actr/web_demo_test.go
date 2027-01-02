package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/daemonlog"
	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebDemoJobCountsAndServiceControls(t *testing.T) {
	var cfg web.ServerConfig
	ctx := context.Background()
	cleanup, err := configureDemoWeb(ctx, &cfg, engine.NewSecretMasker())
	require.NoError(t, err)
	defer cleanup()

	srv := web.NewServer(cfg)
	read := func(path string, response any) {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1"+path, nil))
		require.Equal(t, http.StatusOK, rec.Code)
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), response))
	}
	require.Eventually(t, func() bool {
		_, count, err := cfg.RunStore.GetRuns(ctx, 1, 0, "", "running", "")
		return err == nil && count == 1
	}, 2*time.Second, 10*time.Millisecond)

	var status web.StatusResponse
	read("/api/status", &status)
	assert.True(t, status.DaemonConnected)
	assert.Equal(t, 1, status.ActiveJobs)
	assert.Equal(t, 1, status.QueuedJobs)
	assert.Equal(t, 8, status.MaxConcurrentJobs)
	var runners []web.RunnerInfo
	read("/api/runners", &runners)
	require.Len(t, runners, 2)
	assert.Equal(t, 1, runners[0].ActiveSlots)
	assert.Equal(t, 1, runners[0].QueuedJobs)
	assert.Equal(t, 0, runners[1].ActiveSlots)

	require.NoError(t, cfg.DaemonController.Stop())
	read("/api/status", &status)
	assert.False(t, status.DaemonConnected)
	assert.Zero(t, status.ActiveJobs)
	run, err := cfg.RunStore.GetRun(ctx, "job-live-1")
	require.NoError(t, err)
	require.NotNil(t, run)
	assert.Equal(t, monitor.StatusInterrupted, run.Status)

	require.NoError(t, cfg.DaemonController.Start())
	read("/api/status", &status)
	assert.True(t, status.DaemonConnected)
}

func TestSeedDemoDaemonLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daemon.log")
	require.NoError(t, seedDemoDaemonLog(path))
	page, err := daemonlog.Read(t.Context(), path, daemonlog.Query{Limit: 500})
	require.NoError(t, err)
	require.Greater(t, len(page.Events), 50)
	for _, entry := range page.Events {
		assert.NotEmpty(t, entry.Level, entry.Message)
		assert.NotEmpty(t, entry.Time, entry.Message)
	}
}
