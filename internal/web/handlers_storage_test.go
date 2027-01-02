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

type fakeStorage struct {
	err      error
	cleaned  []StorageItemID
	separate []bool
}

func (f *fakeStorage) SetSeparateCaches(_ context.Context, on bool) error {
	f.separate = append(f.separate, on)
	return f.err
}

func (f *fakeStorage) Status(context.Context) (StorageStatus, error) {
	return StorageStatus{State: "ready"}, nil
}

func (f *fakeStorage) CleanUp(_ context.Context, items []StorageItemID) error {
	f.cleaned = items
	return f.err
}

func TestStorageHandlers(t *testing.T) {
	const body = `{"items":["job_folders"]}`
	for _, tc := range []struct {
		name, method, path, body, origin string
		err                              error
		missing                          bool
		code                             int
	}{
		{name: "status", method: "GET", path: "/api/storage", code: 200},
		{name: "status without manager", method: "GET", path: "/api/storage", missing: true, code: 503},
		{name: "clean", method: "POST", path: "/api/storage/cleanup", body: body, code: 202},
		{name: "clean without manager", method: "POST", path: "/api/storage/cleanup", body: body, missing: true, code: 503},
		{name: "foreign origin", method: "POST", path: "/api/storage/cleanup", body: body, origin: "http://foreign.example", code: 403},
		{name: "unknown field", method: "POST", path: "/api/storage/cleanup", body: `{"items":[],"path":"/"}`, code: 400},
		{name: "two bodies", method: "POST", path: "/api/storage/cleanup", body: body + body, code: 400},
		{name: "too large", method: "POST", path: "/api/storage/cleanup", body: `{"items":["` + strings.Repeat("a", 5000) + `"]}`, code: 400},
		{name: "busy", method: "POST", path: "/api/storage/cleanup", body: body, err: ErrStorageBusy, code: 409},
		{name: "jobs", method: "POST", path: "/api/storage/cleanup", body: body, err: ErrStorageJobsRunning, code: 409},
		{name: "item", method: "POST", path: "/api/storage/cleanup", body: body, err: ErrStorageItem, code: 400},
		{name: "unknown daemon", method: "POST", path: "/api/storage/cleanup", body: body, err: ErrStorageDaemonUnknown, code: 503},
		{name: "other", method: "POST", path: "/api/storage/cleanup", body: body, err: errors.New("/secret/path"), code: 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeStorage{err: tc.err}
			cfg := ServerConfig{Storage: fake}
			if tc.missing {
				cfg.Storage = nil
			}
			request := httptest.NewRequest(tc.method, "http://localhost"+tc.path, strings.NewReader(tc.body))
			if tc.origin != "" {
				request.Header.Set("Origin", tc.origin)
			}
			response := httptest.NewRecorder()
			NewServer(cfg).ServeHTTP(response, request)
			assert.Equal(t, tc.code, response.Code, response.Body.String())
			assert.NotContains(t, response.Body.String(), "/secret/path")
			if tc.code == http.StatusForbidden {
				assert.Nil(t, fake.cleaned)
			}
		})
	}
}

func TestStorageCachesHandler(t *testing.T) {
	for _, tc := range []struct {
		name, body, origin string
		err                error
		missing            bool
		code               int
		want               []bool
	}{
		{name: "on", body: `{"separate":true}`, code: 200, want: []bool{true}},
		{name: "off", body: `{"separate":false}`, code: 200, want: []bool{false}},
		{name: "missing field", body: `{}`, code: 400},
		{name: "null", body: `{"separate":null}`, code: 400},
		{name: "text", body: `{"separate":"yes"}`, code: 400},
		{name: "unknown field", body: `{"separate":true,"dir":"/"}`, code: 400},
		{name: "two bodies", body: `{"separate":true}{}`, code: 400},
		{name: "too large", body: `{"separate":` + strings.Repeat(" ", 5000) + `true}`, code: 400},
		{name: "foreign origin", body: `{"separate":true}`, origin: "http://foreign.example", code: 403},
		{name: "without manager", body: `{"separate":true}`, missing: true, code: 503},
		{name: "failed save", body: `{"separate":true}`, err: errors.New("/secret/path"), code: 500, want: []bool{true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeStorage{err: tc.err}
			cfg := ServerConfig{Storage: fake}
			if tc.missing {
				cfg.Storage = nil
			}
			request := httptest.NewRequest("PUT", "http://localhost/api/storage/caches", strings.NewReader(tc.body))
			if tc.origin != "" {
				request.Header.Set("Origin", tc.origin)
			}
			response := httptest.NewRecorder()
			NewServer(cfg).ServeHTTP(response, request)
			assert.Equal(t, tc.code, response.Code, response.Body.String())
			assert.Equal(t, tc.want, fake.separate)
			assert.NotContains(t, response.Body.String(), "/secret/path")
			if tc.code == http.StatusOK {
				assert.Contains(t, response.Body.String(), `"separate_caches":null`)
			}
		})
	}
}

func TestStorageAuth(t *testing.T) {
	server := NewServer(ServerConfig{Storage: &fakeStorage{}, AuthToken: "test-access-token"})
	for method, path := range map[string]string{"GET": "/api/storage", "POST": "/api/storage/cleanup"} {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(method, "http://localhost"+path, nil))
		assert.Equal(t, http.StatusUnauthorized, response.Code, path)
	}
}
