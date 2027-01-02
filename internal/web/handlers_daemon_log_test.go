package web

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/daemonlog"
	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const daemonLine = "time=2027-01-02T10:11:12Z level=WARN msg=\"saw vaultvalue\" token=abc\n"

func TestDaemonLogList(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "daemon.log"), []byte(daemonLine), 0o600))
	masker := engine.NewSecretMasker()
	masker.AddMask("vaultvalue")
	server := NewServer(ServerConfig{ConfigDir: dir, Masker: masker})
	get := func(params string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "http://localhost/api/daemon-log?"+params, nil))
		return response
	}

	response := get("level=warning")
	require.Equal(t, http.StatusOK, response.Code)
	assert.JSONEq(t, fmt.Sprintf(`{"events":[{"id":1,"time":"2027-01-02T10:11:12Z","level":"warning","message":"saw ***","fields":"token=***"}],"has_more":false,"cursor":%d}`, len(daemonLine)+1), response.Body.String())
	var page daemonlog.Page
	require.NoError(t, json.Unmarshal(get("q=vaultvalue").Body.Bytes(), &page))
	assert.Empty(t, page.Events)

	for _, params := range []string{"limit=0", "limit=501", "limit=", "before=bad", "after=0", "before=3&after=1", "level=verbose", "q=%invalid"} {
		assert.Equal(t, http.StatusBadRequest, get(params).Code, params)
	}
}

func TestDaemonLogAuthAndOrigin(t *testing.T) {
	server := NewServer(ServerConfig{ConfigDir: t.TempDir(), PublicURL: "https://a.example"})
	key := newKey(t, server, "boss", webauth.Admin)
	for _, path := range []string{"", "/stream"} {
		req := httptest.NewRequest(http.MethodGet, "http://localhost/api/daemon-log"+path, nil)
		response := httptest.NewRecorder()
		server.ServeHTTP(response, req)
		assert.Equal(t, http.StatusUnauthorized, response.Code)

		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Origin", "http://foreign.example")
		response = httptest.NewRecorder()
		server.ServeHTTP(response, req)
		assert.Equal(t, http.StatusForbidden, response.Code)
	}
}

func TestDaemonLogStream(t *testing.T) {
	path := filepath.Join(t.TempDir(), "daemon.log")
	require.NoError(t, os.WriteFile(path, []byte(daemonLine), 0o600))
	server := httptest.NewServer(NewServer(ServerConfig{DaemonLogPath: path}))
	defer server.Close()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+"/api/daemon-log/stream", nil)
	require.NoError(t, err)
	response, err := server.Client().Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	require.Equal(t, "text/event-stream", response.Header.Get("Content-Type"))
	reader := bufio.NewReader(response.Body)
	frame := func() string {
		var lines []string
		for {
			line, err := reader.ReadString('\n')
			require.NoError(t, err)
			if line == "\n" {
				return strings.Join(lines, "")
			}
			lines = append(lines, line)
		}
	}
	require.Equal(t, ": connected\n", frame())

	const added = "time=2027-01-02T10:11:13Z level=INFO msg=next\n"
	require.NoError(t, os.WriteFile(path, []byte(daemonLine+added), 0o600))
	got := frame()
	assert.Contains(t, got, fmt.Sprintf("id: %d\nevent: daemon-log\ndata: {\"id\":%d,", len(daemonLine+added)+1, len(daemonLine)+1))
	assert.Contains(t, got, `"message":"next"`)

	require.NoError(t, os.WriteFile(path, nil, 0o600))
	assert.Equal(t, "id: 1\nevent: reset\ndata: {}\n", frame())
	require.NoError(t, os.WriteFile(path, []byte(added), 0o600))
	assert.Contains(t, frame(), `"id":1,`)
}
