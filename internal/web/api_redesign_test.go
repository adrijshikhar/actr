package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockUptimeMetricsProvider struct {
	metrics *monitor.RunnerMetrics
	err     error
	uptime  int64
	upErr   error
}

func (m *mockUptimeMetricsProvider) GetCurrentMetrics(_ context.Context) (*monitor.RunnerMetrics, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.metrics, nil
}

func (m *mockUptimeMetricsProvider) GetUptime(_ context.Context) (int64, error) {
	if m.upErr != nil {
		return 0, m.upErr
	}
	return m.uptime, nil
}

func TestServer_Status_MaxConcurrentJobsAndDaemonUptime(t *testing.T) {
	t.Run("explicit MaxConcurrentJobs and connected daemon uptime", func(t *testing.T) {
		srv := NewServer(ServerConfig{
			Version:           "v0.5.0",
			MaxConcurrentJobs: 4,
			DaemonController:  &mockDaemonController{statusStr: "running"},
			MetricsProvider: &mockUptimeMetricsProvider{
				metrics: &monitor.RunnerMetrics{Timestamp: time.Now()},
				uptime:  342,
			},
		})
		// Ensure web server uptime (0s) is not confused with daemon uptime (342s).
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/status", nil)
		srv.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var resp StatusResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.True(t, resp.DaemonConnected)
		assert.Equal(t, 4, resp.MaxConcurrentJobs)
		assert.Equal(t, int64(342), resp.UptimeSeconds)
	})

	t.Run("disconnected daemon returns uptime 0 even after time elapses", func(t *testing.T) {
		srv := NewServer(ServerConfig{
			DaemonController: &mockDaemonController{statusStr: "installed/stopped"},
			MetricsProvider: &mockUptimeMetricsProvider{
				err:    errors.New("socket unreachable"),
				uptime: 999,
				upErr:  errors.New("socket unreachable"),
			},
		})
		srv.startTime = time.Now().Add(-2 * time.Hour)

		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/status", nil)
		srv.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)

		var resp StatusResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.False(t, resp.DaemonConnected)
		assert.Equal(t, int64(0), resp.UptimeSeconds)
	})

	t.Run("resolves MaxConcurrentJobs from multi-repo config default 2 and single runner 1", func(t *testing.T) {
		multiDir := t.TempDir()
		multiYAML := "version: \"1\"\nrepos:\n  app:\n    url: https://github.com/owner/app\n"
		require.NoError(t, os.WriteFile(filepath.Join(multiDir, "config.yaml"), []byte(multiYAML), 0o600))

		srvMulti := NewServer(ServerConfig{ConfigDir: multiDir})
		rec := httptest.NewRecorder()
		srvMulti.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/status", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		var multiResp StatusResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &multiResp))
		assert.Equal(t, 2, multiResp.MaxConcurrentJobs)

		singleDir := t.TempDir()
		runnerJSON := `{"agentName":"local","url":"https://github.com/owner/repo"}`
		require.NoError(t, os.WriteFile(filepath.Join(singleDir, ".runner"), []byte(runnerJSON), 0o600))

		srvSingle := NewServer(ServerConfig{ConfigDir: singleDir})
		rec = httptest.NewRecorder()
		srvSingle.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/status", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		var singleResp StatusResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &singleResp))
		assert.Equal(t, 1, singleResp.MaxConcurrentJobs)
	})
}

func TestServer_Service_DaemonSocketAndRealTransitionStatus(t *testing.T) {
	t.Run("GET /api/service returns daemon_socket from DaemonSocket or ConfigDir", func(t *testing.T) {
		srv := NewServer(ServerConfig{
			DaemonController: &mockDaemonController{statusStr: "running"},
			DaemonSocket:     "/tmp/custom-actr/daemon.sock",
		})
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/service", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		var resp serviceStatusResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, "/tmp/custom-actr/daemon.sock", resp.DaemonSocket)

		cfgDir := t.TempDir()
		srvCfg := NewServer(ServerConfig{
			DaemonController: &mockDaemonController{statusStr: "installed/stopped"},
			ConfigDir:        cfgDir,
		})
		rec = httptest.NewRecorder()
		srvCfg.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/service", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		resp = serviceStatusResponse{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, filepath.Join(cfgDir, "daemon.sock"), resp.DaemonSocket)

		srvDemo := NewServer(ServerConfig{
			DaemonController: &mockDaemonController{statusStr: "running"},
			ConfigDir:        cfgDir,
			DemoMode:         true,
		})
		rec = httptest.NewRecorder()
		srvDemo.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/service", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		resp = serviceStatusResponse{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Empty(t, resp.DaemonSocket)
	})

	t.Run("POST /api/service/start and stop return real queried status", func(t *testing.T) {
		// Start succeeds, but service immediately exits -> status is installed/stopped (not "started")
		ctrlCrashed := &mockDaemonController{statusStr: "installed/stopped"}
		srvCrashed := NewServer(ServerConfig{DaemonController: ctrlCrashed})
		rec := httptest.NewRecorder()
		srvCrashed.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/service/start", nil))
		require.Equal(t, http.StatusOK, rec.Code)
		var resp serviceActionResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, "installed/stopped", resp.Status)

		// Stop succeeds, but the daemon is still running.
		ctrlStillRunning := &mockDaemonController{statusStr: "running"}
		srvStillRunning := NewServer(ServerConfig{DaemonController: ctrlStillRunning})
		rec = httptest.NewRecorder()
		srvStillRunning.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/service/stop", nil))
		require.Equal(t, http.StatusAccepted, rec.Code)
		resp = serviceActionResponse{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		assert.Equal(t, "stopping", resp.Status)
	})
}

func TestServer_Runs_SearchWorkflowAndCancelledStatus(t *testing.T) {
	store := &mockRunStore{
		runs: []*history.RunRecord{
			{ID: "run-1", Name: "Build Linux", Workflow: "Release Pipeline", Status: monitor.StatusCancelled},
			{ID: "run-2", Name: "Lint", Workflow: "Pull Request CI", Status: monitor.StatusFailed},
		},
	}
	srv := NewServer(ServerConfig{RunStore: store})

	// Case-insensitive match against workflow
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/runs?q=release%20pipeline", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var list RunsListResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	require.Equal(t, 1, list.Total)
	assert.Equal(t, "run-1", list.Runs[0].ID)

	// Status filter for cancelled returns only cancelled, leaving failed untouched
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/runs?status=cancelled", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	list = RunsListResponse{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &list))
	require.Equal(t, 1, list.Total)
	assert.Equal(t, monitor.StatusCancelled, list.Runs[0].Status)
}

func TestServer_SecurityInvariants_NewFieldsAndActions(t *testing.T) {
	srv := NewServer(ServerConfig{
		Host:              "0.0.0.0",
		AuthToken:         "secret-token-xyz",
		DaemonController:  &mockDaemonController{statusStr: "running"},
		DaemonSocket:      "/tmp/actr/daemon.sock",
		MaxConcurrentJobs: 2,
		RunStore:          &mockRunStore{},
	})

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/status"},
		{http.MethodGet, "/api/service"},
		{http.MethodPost, "/api/service/start"},
		{http.MethodPost, "/api/service/stop"},
		{http.MethodGet, "/api/runs?q=ci"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, "http://127.0.0.1:18490"+tc.path, nil)
		srv.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, "%s %s must require auth", tc.method, tc.path)
	}

	// Cross-site and cross-origin checks remain enforced on service actions even with valid Bearer token
	for _, tc := range []struct {
		name      string
		secFetch  string
		origin    string
		host      string
		wantError bool
	}{
		{"cross-site Sec-Fetch-Site", "cross-site", "", "127.0.0.1:18490", true},
		{"external Origin", "", "https://evil.example", "127.0.0.1:18490", true},
		{"cross-port local Origin", "", "http://127.0.0.1:3000", "127.0.0.1:18490", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:18490/api/service/start", nil)
			req.Host = tc.host
			req.Header.Set("Authorization", "Bearer secret-token-xyz")
			if tc.secFetch != "" {
				req.Header.Set("Sec-Fetch-Site", tc.secFetch)
			}
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			srv.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusForbidden, rec.Code)
		})
	}
}

func TestServiceStopPendingReturnsAccepted(t *testing.T) {
	srv := NewServer(ServerConfig{
		DaemonController: &mockDaemonController{stopErr: service.ErrStopPending, statusStr: "stopping"},
	})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://127.0.0.1/api/service/stop", nil))
	require.Equal(t, http.StatusAccepted, rec.Code)
	var result serviceActionResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Equal(t, "stopping", result.Status)
}
