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

type fakeUpdates struct {
	err      error
	whenIdle bool
	policy   UpdatePolicy
	calls    int
}

func (f *fakeUpdates) Status(context.Context) (UpdateStatus, error) {
	return UpdateStatus{Current: "0.5.0", State: "idle"}, nil
}

func (f *fakeUpdates) Check(ctx context.Context) (UpdateStatus, error) {
	f.calls++
	st, _ := f.Status(ctx)
	return st, f.err
}

func (f *fakeUpdates) Install(_ context.Context, whenIdle bool) error {
	f.calls++
	f.whenIdle = whenIdle
	return f.err
}

func (f *fakeUpdates) Cancel(context.Context) error { f.calls++; return f.err }

func (f *fakeUpdates) SetPolicy(_ context.Context, p UpdatePolicy) error {
	f.calls++
	f.policy = p
	return f.err
}

func TestUpdateHandlers(t *testing.T) {
	const install, policy = "/api/update/install", "/api/update/policy"
	tests := []struct {
		name, method, path, body, origin string
		err                              error
		want, calls                      int
	}{
		{"status", "GET", "/api/update", "", "", nil, 200, 0},
		{"check", "POST", "/api/update/check", "", "", nil, 200, 1},
		{"check fails", "POST", "/api/update/check", "", "", errors.Join(ErrUpdateCheck, errors.New("/secret/path")), 502, 1},
		{"install", "POST", install, `{"when":"idle"}`, "", nil, 202, 1},
		{"install busy", "POST", install, `{"when":"now"}`, "", ErrUpdateBusy, 409, 1},
		{"install none", "POST", install, `{"when":"now"}`, "", ErrUpdateNone, 409, 1},
		{"install blocked", "POST", install, `{"when":"now"}`, "", ErrUpdateBlocked, 409, 1},
		{"install other", "POST", install, `{"when":"now"}`, "", errors.New("/secret/path"), 500, 1},
		{"install bad when", "POST", install, `{"when":"later"}`, "", nil, 400, 0},
		{"install extra field", "POST", install, `{"when":"now","version":"9.9.9"}`, "", nil, 400, 0},
		{"install two values", "POST", install, `{"when":"now"}{}`, "", nil, 400, 0},
		{"install too long", "POST", install, `{"when":"` + strings.Repeat("a", 5000) + `"}`, "", nil, 400, 0},
		{"cancel", "DELETE", install, "", "", nil, 200, 1},
		{"cancel late", "DELETE", install, "", "", ErrUpdateNoCancel, 409, 1},
		{"policy", "PUT", policy, `{"policy":"nightly"}`, "", nil, 200, 1},
		{"policy unknown", "PUT", policy, `{"policy":"x"}`, "", ErrUpdatePolicy, 400, 1},
		{"foreign check", "POST", "/api/update/check", "", "http://evil.example", nil, 403, 0},
		{"foreign install", "POST", install, `{"when":"now"}`, "http://evil.example", nil, 403, 0},
		{"foreign cancel", "DELETE", install, "", "http://evil.example", nil, 403, 0},
		{"foreign policy", "PUT", policy, `{"policy":"ask"}`, "http://evil.example", nil, 403, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeUpdates{err: tt.err}
			srv := NewServer(ServerConfig{Updates: fake})
			req := httptest.NewRequest(tt.method, "http://localhost"+tt.path, strings.NewReader(tt.body))
			if tt.origin != "" {
				req.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, req)
			assert.Equal(t, tt.want, rec.Code, rec.Body.String())
			assert.Equal(t, tt.calls, fake.calls)
			assert.NotContains(t, rec.Body.String(), "/secret")
		})
	}
}

func TestUpdateHandlersNeedAManagerAndAToken(t *testing.T) {
	routes := [][2]string{
		{"GET", "/api/update"}, {"POST", "/api/update/check"}, {"POST", "/api/update/install"},
		{"DELETE", "/api/update/install"}, {"PUT", "/api/update/policy"},
	}
	for _, r := range routes {
		rec := httptest.NewRecorder()
		NewServer(ServerConfig{}).mux.ServeHTTP(rec, httptest.NewRequest(r[0], r[1], nil))
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, r)

		rec = httptest.NewRecorder()
		NewServer(ServerConfig{PublicURL: "https://a.example", Updates: &fakeUpdates{}}).ServeHTTP(rec, httptest.NewRequest(r[0], "http://localhost"+r[1], nil))
		assert.Equal(t, http.StatusUnauthorized, rec.Code, r)
	}
}
