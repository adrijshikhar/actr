package web

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockTelemetryHistoryStore struct {
	mockRunStore
	samples []*monitor.TelemetrySample
	lastRun string
	lastLim int
}

func (m *mockTelemetryHistoryStore) GetTelemetryHistory(_ context.Context, runID string, limit int) ([]*monitor.TelemetrySample, error) {
	m.lastRun = runID
	m.lastLim = limit
	return m.samples, nil
}

func TestServer_AuthTokenAndCookieExchange(t *testing.T) {
	srv := NewServer(ServerConfig{
		Host:      "0.0.0.0",
		AuthToken: "super-secret-token",
	})

	// 0. Minimal /api/health probe stays unauthenticated even with AuthToken set
	req := httptest.NewRequest(http.MethodGet, "http://192.168.1.50:18490/api/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// 1. Unauthenticated /api request returns 401
	req = httptest.NewRequest(http.MethodGet, "http://192.168.1.50:18490/api/status", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)

	// 2. Bearer token succeeds even on non-loopback Host
	req = httptest.NewRequest(http.MethodGet, "http://192.168.1.50:18490/api/status", nil)
	req.Header.Set("Authorization", "Bearer super-secret-token")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// 3. Browser GET /?token=... exchanges for HttpOnly SameSite=Strict cookie and redirects to /
	req = httptest.NewRequest(http.MethodGet, "http://192.168.1.50:18490/?token=super-secret-token&view=metrics", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/?view=metrics", rec.Header().Get("Location"))
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	assert.Equal(t, authCookieName, cookies[0].Name)
	assert.True(t, cookies[0].HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, cookies[0].SameSite)

	// 4. Subsequent /api request with cookie succeeds
	req = httptest.NewRequest(http.MethodGet, "http://192.168.1.50:18490/api/status", nil)
	req.AddCookie(cookies[0])
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)

	// 5. Protocol-relative path cannot trigger an open redirect
	req = httptest.NewRequest(http.MethodGet, "http://192.168.1.50:18490//evil.com/?token=super-secret-token", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusFound, rec.Code)
	assert.Equal(t, "/evil.com", rec.Header().Get("Location"))

	// 6. Wrong token still returns 401
	req = httptest.NewRequest(http.MethodGet, "http://192.168.1.50:18490/api/status", nil)
	req.Header.Set("Authorization", "Bearer wrong-token")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestServer_HandleMetricsHistory(t *testing.T) {
	store := &mockTelemetryHistoryStore{
		samples: []*monitor.TelemetrySample{
			{Timestamp: time.Now().UTC(), HostCPU: 42.0, HostTempCelsius: 55.5},
		},
	}
	srv := NewServer(ServerConfig{
		Host:     "127.0.0.1",
		RunStore: store,
	})

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:18490/api/metrics/history?run_id=r1&limit=25", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "r1", store.lastRun)
	assert.Equal(t, 25, store.lastLim)

	var got []*monitor.TelemetrySample
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
	require.Len(t, got, 1)
	assert.InDelta(t, 55.5, got[0].HostTempCelsius, 0.01)

	// Invalid limit returns 400
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:18490/api/metrics/history?limit=-5", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestServer_SecurityHeadersAndHostBypassRemoved(t *testing.T) {
	srv := NewServer(ServerConfig{Host: "127.0.0.1"})

	// Loopback host succeeds and includes Content-Security-Policy
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:18490/api/health", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	csp := rec.Header().Get("Content-Security-Policy")
	assert.Contains(t, csp, "default-src 'self'")
	assert.Contains(t, csp, "frame-ancestors 'none'")
	assert.Contains(t, csp, "https://fonts.googleapis.com")
	assert.Contains(t, csp, "https://fonts.gstatic.com")

	// example.com is no longer bypassed in tests
	req = httptest.NewRequest(http.MethodGet, "http://example.com/api/health", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestServer_TokenRedirectRejectsBackslashAndControlChars(t *testing.T) {
	srv := NewServer(ServerConfig{
		Host:      "0.0.0.0",
		AuthToken: "super-secret-token",
	})

	cases := []struct {
		name   string
		target string
	}{
		{"backslash", `/\evil.com?token=super-secret-token`},
		{"crlf", "/ok\r\nSet-Cookie:x?token=super-secret-token"},
		{"tab", "/ok\tevil?token=super-secret-token"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://192.168.1.50:18490/", nil)
			req.URL.Path = strings.SplitN(tc.target, "?", 2)[0]
			req.URL.RawQuery = "token=super-secret-token"
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)
			assert.Equal(t, http.StatusFound, rec.Code)
			assert.Equal(t, "/", rec.Header().Get("Location"))
		})
	}
}

func TestServer_SecureCookieOption(t *testing.T) {
	srv := NewServer(ServerConfig{
		Host:         "0.0.0.0",
		AuthToken:    "super-secret-token",
		SecureCookie: true,
	})

	req := httptest.NewRequest(http.MethodGet, "http://192.168.1.50:18490/?token=super-secret-token", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusFound, rec.Code)
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	assert.True(t, cookies[0].Secure)
}

func TestServer_OriginStrictHostPortMatch(t *testing.T) {
	srv := NewServer(ServerConfig{
		Host:          "127.0.0.1",
		SecretManager: newMockSecretManager(),
	})

	// Origin without port must NOT match Host with explicit port 18490
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:18490/api/secrets", strings.NewReader(`{"key":"K","value":"V"}`))
	req.Header.Set("Origin", "http://127.0.0.1")
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

type scopeRejectingSecretManager struct {
	*mockSecretManager
}

func (s *scopeRejectingSecretManager) SetSecret(_ context.Context, _, _, scope string) error {
	if scope != "" && scope != "global" {
		return fmt.Errorf("%w: %q", ErrUnsupportedSecretScope, scope)
	}
	return nil
}

func TestServer_SecretsUnsupportedScopeReturns400AndSanitizes500(t *testing.T) {
	sm := &scopeRejectingSecretManager{mockSecretManager: newMockSecretManager()}
	srv := NewServer(ServerConfig{SecretManager: sm})

	// Non-global scope returns 400
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:18490/api/secrets", strings.NewReader(`{"key":"K","value":"V","scope":"repo:owner/name"}`))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "global")

	// Raw internal errors are sanitized on 500
	smErr := newMockSecretManager()
	smErr.setErr = errors.New("sensitive-internal-secret-path")
	smErr.listErr = errors.New("sensitive-list-error")
	smErr.secrets["X"] = "val"
	smErr.delErr = errors.New("sensitive-del-error")
	srvErr := NewServer(ServerConfig{SecretManager: smErr})

	for _, tc := range []struct {
		method string
		path   string
		body   string
		leak   string
	}{
		{http.MethodGet, "/api/secrets", "", "sensitive-list-error"},
		{http.MethodPost, "/api/secrets", `{"key":"K","value":"V"}`, "sensitive-internal-secret-path"},
		{http.MethodDelete, "/api/secrets/X", "", "sensitive-del-error"},
	} {
		req = httptest.NewRequest(tc.method, "http://127.0.0.1:18490"+tc.path, strings.NewReader(tc.body))
		rec = httptest.NewRecorder()
		srvErr.ServeHTTP(rec, req)
		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.NotContains(t, rec.Body.String(), tc.leak)
	}
}

func TestServer_StatusSumsAllRunners(t *testing.T) {
	prov := &mockRunnerProvider{
		runners: []RunnerInfo{
			{Repo: "r1", Name: "runner-1", QueuedJobs: 2, ActiveSlots: 1},
			{Repo: "r2", Name: "runner-2", QueuedJobs: 3, ActiveSlots: 4},
			{Repo: "r3", Name: "runner-3", QueuedJobs: 1, ActiveSlots: 2},
		},
	}
	srv := NewServer(ServerConfig{RunnerProvider: prov})

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:18490/api/status", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)

	var resp StatusResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, 6, resp.QueuedJobs)
	assert.Equal(t, 7, resp.ActiveJobs)
	assert.Equal(t, 3, resp.TotalRunners)
}

type statusCountingRunStore struct {
	mockRunStore
	queued       int
	running      int
	countCalls   int
	getRunsCalls int
}

func (s *statusCountingRunStore) CountRunsByStatus(_ context.Context) (int, int, error) {
	s.countCalls++
	return s.queued, s.running, nil
}

func (s *statusCountingRunStore) GetRuns(ctx context.Context, limit, offset int, repo, status, q string) ([]*history.RunRecord, int, error) {
	s.getRunsCalls++
	return s.mockRunStore.GetRuns(ctx, limit, offset, repo, status, q)
}

func TestServer_StatusAndRunnersUseRunStatusCounterFastPath(t *testing.T) {
	store := &statusCountingRunStore{queued: 0, running: 0}
	prov := &mockRunnerProvider{
		runners: []RunnerInfo{
			{Repo: "r1", Name: "runner-1"},
			{Repo: "r2", Name: "runner-2"},
		},
	}
	srv := NewServer(ServerConfig{RunStore: store, RunnerProvider: prov})

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:18490/api/status", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 1, store.countCalls)
	assert.Equal(t, 0, store.getRunsCalls)

	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:18490/api/runners", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, 2, store.countCalls)
	assert.Equal(t, 0, store.getRunsCalls)
}

func TestServer_RunLogsBoundedPaginationAndTail(t *testing.T) {
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = fmt.Sprintf("line-%d", i)
	}
	store := &mockRunStore{
		runs: []*history.RunRecord{
			{
				ID: "run-paged",
				Steps: []*history.StepRecord{
					{ID: "s1", Name: "step1"},
					{ID: "s2", Name: "step2"},
				},
			},
		},
		logs: map[string][]string{
			"s1": lines[:5],
			"s2": lines[5:],
		},
	}
	srv := NewServer(ServerConfig{RunStore: store})

	// Offset + max_lines
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:18490/api/runs/run-paged/logs?offset=2&max_lines=3", nil)
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var resp LogsResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, []string{"line-2", "line-3", "line-4"}, resp.Logs)
	assert.True(t, resp.Truncated)

	// Tail=true + max_lines
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:18490/api/runs/run-paged/logs?tail=true&max_lines=4", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	resp = LogsResponse{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Equal(t, []string{"line-6", "line-7", "line-8", "line-9"}, resp.Logs)
	assert.True(t, resp.Truncated)

	// Small run returns untruncated
	req = httptest.NewRequest(http.MethodGet, "http://127.0.0.1:18490/api/runs/run-paged/logs", nil)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	resp = LogsResponse{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
	assert.Len(t, resp.Logs, 10)
	assert.False(t, resp.Truncated)
}

func TestServer_LogsStreamEmitsHeartbeat(t *testing.T) {
	orig := sseHeartbeatInterval
	sseHeartbeatInterval = 25 * time.Millisecond
	defer func() { sseHeartbeatInterval = orig }()

	sub := &mockEventSubscriber{eventsCh: make(chan monitor.Event)}
	srv := NewServer(ServerConfig{EventSubscriber: sub})
	ts := httptest.NewServer(srv)
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/runs/run-hb/logs/stream", nil)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	scanner := bufio.NewScanner(resp.Body)
	require.True(t, scanner.Scan(), "expected SSE heartbeat line")
	assert.Equal(t, ": ping", scanner.Text())
	cancel()
}
