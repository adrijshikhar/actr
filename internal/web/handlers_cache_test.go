package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeCacheManager struct {
	status    CacheStatus
	statusErr error
	cleanRes  CacheCleanResult
	cleanErr  error
	lastReq   *CacheCleanRequest
}

func (f *fakeCacheManager) Status(context.Context) (CacheStatus, error) {
	if f.statusErr != nil {
		return CacheStatus{}, f.statusErr
	}
	return f.status, nil
}

func (f *fakeCacheManager) Clean(_ context.Context, req CacheCleanRequest) (CacheCleanResult, error) {
	cp := req
	f.lastReq = &cp
	if f.cleanErr != nil {
		return CacheCleanResult{}, f.cleanErr
	}
	return f.cleanRes, nil
}

func TestCacheHandlers(t *testing.T) {
	const validBody = `{"kind":"go-build","dry_run":true}`
	for _, tc := range []struct {
		name, method, path, body, origin string
		err                              error
		missing                          bool
		code                             int
	}{
		{name: "status", method: "GET", path: "/api/cache", code: 200},
		{name: "status without manager", method: "GET", path: "/api/cache", missing: true, code: 503},
		{name: "clean", method: "POST", path: "/api/cache/clean", body: validBody, code: 200},
		{name: "clean without manager", method: "POST", path: "/api/cache/clean", body: validBody, missing: true, code: 503},
		{name: "foreign origin", method: "POST", path: "/api/cache/clean", body: validBody, origin: "http://foreign.example", code: 403},
		{name: "unknown field", method: "POST", path: "/api/cache/clean", body: `{"kind":"go-build","extra":true}`, code: 400},
		{name: "two bodies", method: "POST", path: "/api/cache/clean", body: validBody + validBody, code: 400},
		{name: "too large", method: "POST", path: "/api/cache/clean", body: `{"kind":"` + strings.Repeat("a", 5000) + `"}`, code: 400},
		{name: "busy", method: "POST", path: "/api/cache/clean", body: validBody, err: ErrCacheBusy, code: 409},
		{name: "jobs running", method: "POST", path: "/api/cache/clean", body: validBody, err: ErrCacheJobsRunning, code: 409},
		{name: "invalid request", method: "POST", path: "/api/cache/clean", body: validBody, err: ErrCacheInvalidRequest, code: 400},
		{name: "unknown daemon", method: "POST", path: "/api/cache/clean", body: validBody, err: ErrCacheDaemonUnknown, code: 503},
		{name: "internal error", method: "POST", path: "/api/cache/clean", body: validBody, err: errors.New("/secret/path"), code: 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeCacheManager{
				status:    CacheStatus{Isolate: true, TotalCacheBytes: 1024},
				statusErr: tc.err,
				cleanRes:  CacheCleanResult{DryRun: true, TotalFreedBytes: 512},
				cleanErr:  tc.err,
			}
			srv := NewServer(ServerConfig{})
			if !tc.missing {
				srv.WithCacheManager(fake)
			}
			req := httptest.NewRequest(tc.method, "http://localhost"+tc.path, strings.NewReader(tc.body))
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)
			assert.Equal(t, tc.code, rec.Code, rec.Body.String())
			assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
			assert.NotContains(t, rec.Body.String(), "/secret/path")
			if tc.code == http.StatusForbidden {
				assert.Nil(t, fake.lastReq)
			}
			if tc.name == "clean" {
				require.NotNil(t, fake.lastReq)
				assert.Equal(t, "go-build", fake.lastReq.Kind)
				assert.True(t, fake.lastReq.DryRun)
				var res CacheCleanResult
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &res))
				assert.Equal(t, int64(512), res.TotalFreedBytes)
			}
		})
	}
}

func TestCacheAuth(t *testing.T) {
	srv := NewServer(ServerConfig{Cache: &fakeCacheManager{}, AuthToken: "test-access-token"})
	for method, path := range map[string]string{"GET": "/api/cache", "POST": "/api/cache/clean"} {
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(method, "http://localhost"+path, nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code, path)
	}
}
