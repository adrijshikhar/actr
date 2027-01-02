package web

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	mcpInitialize = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	mcpListTools  = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
)

// mcpCall is a POST as an MCP client sends it; key "" sends no login.
func mcpCall(target, body, key string) call {
	header := map[string]string{"Content-Type": "application/json", "Accept": "application/json, text/event-stream"}
	if key != "" {
		header["Authorization"] = "Bearer " + key
	}
	return call{method: "POST", target: target, body: body, header: header}
}

func TestMCP_NeedsALogin(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	key := newKey(t, srv, "agent", webauth.Observer)

	for sent, code := range map[string]string{"": "login_key", "nope": "wrong_key"} {
		rec := serve(t, srv, mcpCall("/mcp", mcpInitialize, sent))
		assert.Equal(t, http.StatusUnauthorized, rec.Code, code)
		assert.JSONEq(t, `{"error":"unauthorized","code":"`+code+`"}`, rec.Body.String())
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	}

	rec := serve(t, srv, mcpCall("/mcp", mcpInitialize, key))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"name":"actr"`)

	rec = serve(t, srv, mcpCall("/mcp", mcpListTools, key))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	for _, name := range []string{"actr_status", "actr_list_runs", "actr_get_run", "actr_get_logs", "actr_get_events", "actr_watch_run"} {
		assert.Contains(t, rec.Body.String(), `"`+name+`"`)
	}
}

func TestMCP_RevokedKeyStopsAtTheNextCall(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	key := newKey(t, srv, "agent", webauth.Observer)
	require.Equal(t, http.StatusOK, serve(t, srv, mcpCall("/mcp", mcpListTools, key)).Code)
	require.NoError(t, srv.auth.RevokeKey("agent"))
	assert.Equal(t, http.StatusUnauthorized, serve(t, srv, mcpCall("/mcp", mcpListTools, key)).Code)
}

func TestMCP_NoKeyOnThisComputer(t *testing.T) {
	srv := authServer(t, ServerConfig{Host: "127.0.0.1"})
	rec := serve(t, srv, mcpCall("/mcp", mcpListTools, ""))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"actr_status"`)
	assert.Equal(t, http.StatusUnauthorized, serve(t, srv, mcpCall("/mcp", mcpListTools, "nope")).Code)
}

func TestMCP_RefusesOtherWebsites(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	key := newKey(t, srv, "agent", webauth.Observer)

	c := mcpCall("/mcp", mcpListTools, key)
	c.header["Origin"] = "https://evil.example"
	assert.Equal(t, http.StatusForbidden, serve(t, srv, c).Code)

	c = mcpCall("/mcp", mcpListTools, key)
	c.host = "evil.example"
	assert.Equal(t, http.StatusForbidden, serve(t, srv, c).Code)
}

func TestMCP_BehindAProxyOnThisMachine(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	key := newKey(t, srv, "agent", webauth.Observer)
	web := httptest.NewServer(srv) // a real listener: the SDK looks at the local address
	defer web.Close()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, web.URL+"/mcp", strings.NewReader(mcpListTools))
	require.NoError(t, err)
	for name, value := range mcpCall("/mcp", "", key).header {
		req.Header.Set(name, value)
	}
	req.Host = "a.example"
	resp, err := web.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestMCP_NotThroughAnotherServer(t *testing.T) {
	seen := 0
	other := fakeOther(t, func(http.ResponseWriter, *http.Request) { seen++ })
	srv, key := proxyServer(t, ServerConfig{}, other)
	for _, target := range []string{"/servers/home-server/mcp", "/mcp/"} {
		assert.Equal(t, http.StatusNotFound, serve(t, srv, mcpCall(target, mcpListTools, key)).Code, target)
	}
	assert.Zero(t, seen)
}

func TestWellKnownIsNotThePage(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	for _, target := range []string{"/.well-known/oauth-protected-resource", "/.well-known/oauth-protected-resource/mcp", "/mcp/"} {
		rec := serve(t, srv, call{method: "GET", target: target})
		assert.Equal(t, http.StatusNotFound, rec.Code, target)
		assert.Contains(t, rec.Header().Get("Content-Type"), "application/json", target)
	}
}

func TestReadAPI_OnlyWhatAnObserverMaySee(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	ctx, cancel := context.WithTimeout(context.WithValue(t.Context(), roleContextKey{}, webauth.Admin), 5*time.Second)
	defer cancel()

	var out map[string]any
	for _, path := range []string{"/api/secrets", "/api/keys", "/api/health", "/api/nothing", "/mcp", "/api/runs/x/logs/stream"} {
		assert.ErrorContains(t, srv.readAPI(ctx, path, nil, &out), "not allowed", path)
	}
	// An escaped run id stays one path segment, so it cannot become a stream.
	assert.EqualError(t, srv.readAPI(ctx, "/api/runs/"+url.PathEscape("x/logs/stream"), nil, &out), "run not found")
	require.NoError(t, ctx.Err())

	var name nameResponse
	require.NoError(t, srv.readAPI(ctx, "/api/name", nil, &name))
	assert.Equal(t, webauth.Observer, name.Role)
	assert.EqualError(t, srv.readAPI(ctx, "/api/runner-events", url.Values{"level": {"loud"}}, &out), "invalid level")
}

func TestReadAPI_ResolveRun(t *testing.T) {
	srv := authServer(t, ServerConfig{})
	store := &mockRunStore{}
	srv.cfg.RunStore = store

	_, err := srv.resolveRun(t.Context(), "latest")
	assert.EqualError(t, err, "no runs yet")
	for _, run := range []string{"nope", "", ".", "..", "x/logs/stream"} {
		_, err = srv.resolveRun(t.Context(), run)
		assert.EqualError(t, err, "run not found", "%q", run)
	}

	store.runs = []*history.RunRecord{{ID: "run-2"}, {ID: "run-1"}}
	for run, want := range map[string]string{"latest": "run-2", "run-1": "run-1"} {
		id, err := srv.resolveRun(t.Context(), run)
		require.NoError(t, err)
		assert.Equal(t, want, id)
	}
}

// A subscription would be a stream without an end, past a revoked key and the stop of the server.
func TestMCP_OffersNoSubscription(t *testing.T) {
	srv := authServer(t, ServerConfig{})
	rec := serve(t, srv, mcpCall("/mcp", mcpInitialize, ""))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"tools":{}`)
	assert.NotContains(t, rec.Body.String(), "listChanged")
}
