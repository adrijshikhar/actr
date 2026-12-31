package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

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
