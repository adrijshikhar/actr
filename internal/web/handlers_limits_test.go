package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

type fakeLimits struct {
	err   error
	saved []RetentionLimits
}

func (f *fakeLimits) Limits(context.Context) (RetentionLimits, error) {
	return RetentionLimits{MaxRuns: 50, MaxLogMB: 200, MaxMetricDays: 30}, f.err
}

func (f *fakeLimits) Preview(_ context.Context, l RetentionLimits) (int, error) {
	return l.MaxRuns, f.err
}

func (f *fakeLimits) Save(_ context.Context, l RetentionLimits) (SavedLimits, error) {
	f.saved = append(f.saved, l)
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

func TestLimitsHandlersGuards(t *testing.T) {
	manager := &fakeLimits{}
	guarded := NewServer(ServerConfig{Limits: manager, AuthToken: "test-access-token"})
	empty := NewServer(ServerConfig{})
	for _, call := range []struct{ method, path, body string }{
		{"GET", "", ""}, {"GET", "/preview", ""}, {"PUT", "", limitsBody},
	} {
		assert.Equal(t, http.StatusUnauthorized, serveLimits(guarded, call.method, call.path, call.body).Code, call.path)
		response := serveLimits(empty, call.method, call.path, call.body)
		assert.Equal(t, http.StatusServiceUnavailable, response.Code)
		assert.JSONEq(t, `{"error":"not available"}`, response.Body.String())
	}
	response := serveLimits(guarded, "PUT", "", limitsBody, "Authorization", "Bearer test-access-token", "Origin", "http://foreign.example")
	assert.Equal(t, http.StatusForbidden, response.Code)
	assert.Empty(t, manager.saved)
}
