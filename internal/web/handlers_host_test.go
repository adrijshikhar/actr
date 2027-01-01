package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type statusSnapshotProvider struct {
	calls int
}

func (p *statusSnapshotProvider) GetDaemonSnapshot(context.Context) (*DaemonSnapshot, error) {
	p.calls++
	return &DaemonSnapshot{GlobalMaxJobs: 7, UptimeSeconds: 321}, nil
}

func (*statusSnapshotProvider) GetCurrentMetrics(context.Context) (*monitor.RunnerMetrics, error) {
	return nil, errors.New("status must use the snapshot")
}

func TestStatusDetectsTerminalDaemonFromOneSnapshot(t *testing.T) {
	provider := &statusSnapshotProvider{}
	srv := NewServer(ServerConfig{
		DaemonController:  &mockDaemonController{statusStr: "installed/stopped"},
		MetricsProvider:   provider,
		MaxConcurrentJobs: 4,
	})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/status", nil))
	require.Equal(t, http.StatusOK, rec.Code)

	var status StatusResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &status))
	assert.True(t, status.DaemonConnected)
	assert.Equal(t, int64(321), status.UptimeSeconds)
	assert.Equal(t, 7, status.MaxConcurrentJobs)
	assert.Positive(t, status.CPUCores)
	assert.Equal(t, 1, provider.calls)
}

func TestStatusAndCurrentMetricsShareHostSample(t *testing.T) {
	srv := NewServer(ServerConfig{})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/status", nil))
	var status StatusResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &status))

	getMetrics := func() map[string]json.RawMessage {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/metrics/current", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		var snapshot map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &snapshot))
		return snapshot
	}
	first, second := getMetrics(), getMetrics()
	assert.Equal(t, first["timestamp"], second["timestamp"])
	for _, key := range []string{"disk_write_rate", "disk_total_bytes", "net_rx_rate", "net_tx_rate"} {
		assert.NotContains(t, first, key)
	}
	var cpu *float64
	if rawCPU, ok := first["host_cpu"]; ok {
		require.NoError(t, json.Unmarshal(rawCPU, &cpu))
	}
	assert.Equal(t, status.HostCPU, cpu)
}

func TestHostSampleExpiresAfterSecond(t *testing.T) {
	first := fallbackHostMetrics()
	hostMetricsCache.Lock()
	hostMetricsCache.sample.Timestamp = time.Now().Add(-2 * time.Second)
	hostMetricsCache.Unlock()
	assert.WithinDuration(t, time.Now(), fallbackHostMetrics().Timestamp, time.Second)
	assert.False(t, first.Timestamp.IsZero())
}
