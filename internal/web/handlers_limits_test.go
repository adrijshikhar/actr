package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
)

type fakeLimits struct {
	err   error
	saved []RetentionLimits
	cache []*int64
}

func (f *fakeLimits) Limits(context.Context) (RetentionLimits, error) {
	return RetentionLimits{MaxRuns: 50, MaxLogMB: 200, MaxMetricDays: 30}, f.err
}

func (f *fakeLimits) Preview(_ context.Context, l RetentionLimits) (int, error) {
	return l.MaxRuns, f.err
}

func (f *fakeLimits) Save(_ context.Context, history *RetentionLimits, cacheGB *int64) (SavedLimits, error) {
	var l RetentionLimits
	if history != nil {
		l = *history
	}
	f.saved = append(f.saved, l)
	f.cache = append(f.cache, cacheGB)
	if cacheGB != nil {
		l.MaxCacheGB = *cacheGB
	}
	return SavedLimits{RetentionLimits: l, DeletedRuns: 3}, f.err
}

const limitsBody = `{"max_runs":5,"max_log_mb":6,"max_metric_days":7}`

func serveLimits(s *Server, method, path, body string, header ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://localhost/api/storage/limits"+path, strings.NewReader(body))
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	response := httptest.NewRecorder()
	s.ServeHTTP(response, req)
	return response
}

func TestLimitsHandlers(t *testing.T) {
	const query = "/preview?max_runs=5&max_log_mb=6&max_metric_days=7"
	tests := []struct {
		name, method, path, body string
		err                      error
		code                     int
		want                     string
	}{
		{"get", "GET", "", "", nil, 200, `{"max_runs":50,"max_log_mb":200,"max_metric_days":30}`},
		{"preview", "GET", query, "", nil, 200, `{"runs_to_delete":5}`},
		{"preview missing", "GET", "/preview?max_runs=5", "", nil, 400, `{"error":"invalid limit"}`},
		{"preview not a number", "GET", "/preview?max_runs=x&max_log_mb=6&max_metric_days=7", "", nil, 400, `{"error":"invalid limit"}`},
		{"preview invalid", "GET", query, "", ErrLimitsInvalid, 400, `{"error":"invalid limit"}`},
		{"save", "PUT", "", limitsBody, nil, 200, `{"max_runs":5,"max_log_mb":6,"max_metric_days":7,"deleted_runs":3,"restart_needed":false}`},
		{"save unknown field", "PUT", "", `{"max_runs":5,"x":1}`, nil, 400, `{"error":"invalid request body"}`},
		{"save two values", "PUT", "", limitsBody + limitsBody, nil, 400, `{"error":"invalid request body"}`},
		{"save too big", "PUT", "", `{"max_runs":` + strings.Repeat(" ", 5000) + `1}`, nil, 400, `{"error":"invalid request body"}`},
		{"save invalid", "PUT", "", limitsBody, ErrLimitsInvalid, 400, `{"error":"invalid limit"}`},
		{"internal", "GET", "", "", errors.New("open /secret/path"), 500, `{"error":"internal error"}`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := NewServer(ServerConfig{Limits: &fakeLimits{err: tc.err}})
			response := serveLimits(s, tc.method, tc.path, tc.body)
			assert.Equal(t, tc.code, response.Code)
			assert.JSONEq(t, tc.want, response.Body.String())
		})
	}
}

func TestLimitsHandlersCacheLimit(t *testing.T) {
	gb := func(v int64) *int64 { return &v }
	const head = `{"max_runs":5,"max_log_mb":6,"max_metric_days":7`
	for value, want := range map[string]struct {
		code   int
		cache  *int64
		answer string
	}{
		``:      {200, nil, ``},
		`null`:  {200, gb(0), ``},
		`1`:     {200, gb(1), `"max_cache_gb":1,`},
		`10000`: {200, gb(10000), `"max_cache_gb":10000,`},
		`0`:     {400, nil, ``},
		`-1`:    {400, nil, ``},
		`10001`: {400, nil, ``},
		`1.5`:   {400, nil, ``},
		`"20"`:  {400, nil, ``},
	} {
		t.Run(value, func(t *testing.T) {
			body := head + "}"
			if value != "" {
				body = head + `,"max_cache_gb":` + value + "}"
			}
			manager := &fakeLimits{}
			response := serveLimits(NewServer(ServerConfig{Limits: manager}), "PUT", "", body)
			assert.Equal(t, want.code, response.Code, response.Body.String())
			if want.code != http.StatusOK {
				assert.Empty(t, manager.saved)
				return
			}
			assert.Equal(t, []*int64{want.cache}, manager.cache)
			assert.JSONEq(t, head+`,`+want.answer+`"deleted_runs":3,"restart_needed":false}`, response.Body.String())
		})
	}
}

func TestLimitsHandlersGuards(t *testing.T) {
	manager := &fakeLimits{}
	guarded := NewServer(ServerConfig{Limits: manager, PublicURL: "https://a.example"})
	empty := NewServer(ServerConfig{})
	key := newKey(t, guarded, "boss", webauth.Admin)
	for _, call := range []struct{ method, path, body string }{
		{"GET", "", ""}, {"GET", "/preview", ""}, {"PUT", "", limitsBody},
	} {
		assert.Equal(t, http.StatusUnauthorized, serveLimits(guarded, call.method, call.path, call.body).Code, call.path)
		response := serveLimits(empty, call.method, call.path, call.body)
		assert.Equal(t, http.StatusServiceUnavailable, response.Code)
		assert.JSONEq(t, `{"error":"not available"}`, response.Body.String())
	}
	response := serveLimits(guarded, "PUT", "", limitsBody, "Authorization", "Bearer "+key, "Origin", "http://foreign.example")
	assert.Equal(t, http.StatusForbidden, response.Code)
	assert.Empty(t, manager.saved)
}
