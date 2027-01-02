package web

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/servers"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var serverAndKeyRoutes = []string{
	"GET /api/servers", "POST /api/servers", "PUT /api/servers/{name}", "DELETE /api/servers/{name}",
	"GET /api/keys", "POST /api/keys", "POST /api/keys/{name}/rotate", "DELETE /api/keys/{name}",
}

// otherServer is a second actr server that knows the key "other-key".
func otherServer(t *testing.T) *httptest.Server {
	t.Helper()
	other := httptest.NewServer(authServer(t, ServerConfig{AuthToken: "other-key", Name: "home-server"}))
	t.Cleanup(other.Close)
	return other
}

// closedAddress refuses connections.
func closedAddress(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := l.Addr().String()
	require.NoError(t, l.Close())
	return "http://" + addr
}

func jsonBody(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return string(data)
}

func TestServersRoutes_NeedLoginOnPlainLocal(t *testing.T) {
	srv := authServer(t, ServerConfig{})
	observer := newKey(t, srv, "viewer", webauth.Observer)
	for _, pattern := range serverAndKeyRoutes {
		method, target := split(pattern)
		rec := serve(t, srv, call{method: method, target: target})
		assert.Equal(t, http.StatusUnauthorized, rec.Code, pattern)
		assert.JSONEq(t, `{"error":"unauthorized","code":"login_local"}`, rec.Body.String(), pattern)
		rec = serve(t, srv, call{method: method, target: target, header: bearer(observer)})
		assert.Equal(t, http.StatusForbidden, rec.Code, pattern)
		assert.Contains(t, rec.Body.String(), `"code":"role"`, pattern)
	}
}

func TestServersRoutes_NeedLoginWithToken(t *testing.T) {
	srv := authServer(t, ServerConfig{AuthToken: "own-key"})
	for _, pattern := range serverAndKeyRoutes {
		method, target := split(pattern)
		rec := serve(t, srv, call{method: method, target: target})
		assert.Equal(t, http.StatusUnauthorized, rec.Code, pattern)
		assert.Contains(t, rec.Body.String(), `"code":"login_key"`, pattern)
	}
}

func TestServersRoutes_AddEditRemove(t *testing.T) {
	other := otherServer(t)
	srv := authServer(t, ServerConfig{})
	auth := bearer(newKey(t, srv, "boss", webauth.Admin))
	do := func(method, target, body string, wantCode int, want string) {
		t.Helper()
		rec := serve(t, srv, call{method: method, target: target, body: body, header: auth})
		assert.Equal(t, wantCode, rec.Code, rec.Body.String())
		assert.JSONEq(t, want, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), "other-key")
	}
	saved := func(name, address, role string) string {
		return jsonBody(t, map[string]string{"name": name, "address": address, "role": role})
	}

	do("GET", "/api/servers", "", 200, `{"servers":[]}`)
	do("POST", "/api/servers", jsonBody(t, map[string]string{"address": " " + other.URL + "/ ", "key": " other-key\n"}),
		200, saved("home-server", other.URL, "admin"))
	do("GET", "/api/servers", "", 200, jsonBody(t, map[string]any{
		"servers": []map[string]string{{"name": "home-server", "address": other.URL}},
	}))
	do("PUT", "/api/servers/home-server", `{"key":"other-key"}`, 200, saved("home-server", other.URL, "admin"))

	other.Close()
	do("PUT", "/api/servers/home-server", jsonBody(t, map[string]string{"name": "lab", "address": other.URL}),
		200, saved("lab", other.URL, ""))
	do("PUT", "/api/servers/lab", `{"address":"192.0.2.1"}`, 400, `{"error":"a new address needs its access key","code":"key_needed"}`)
	got, err := servers.Open(srv.cfg.ConfigDir).Get("lab")
	require.NoError(t, err)
	assert.Equal(t, "other-key", got.Key)
	do("DELETE", "/api/servers/lab", "", 200, `{"name":"lab"}`)
	do("GET", "/api/servers", "", 200, `{"servers":[]}`)
}

func TestServersRoutes_Errors(t *testing.T) {
	other := otherServer(t)
	fake := func(h http.HandlerFunc) string {
		ts := httptest.NewServer(h)
		t.Cleanup(ts.Close)
		return ts.URL
	}
	html := fake(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html></html>")) })
	old := fake(func(w http.ResponseWriter, _ *http.Request) { writeJSONError(w, 404, "api endpoint not found") })
	redirect := fake(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	})
	release := make(chan struct{})
	slow := fake(func(http.ResponseWriter, *http.Request) { <-release })
	t.Cleanup(func() { close(release) })
	defer func(d time.Duration) { askTimeout = d }(askTimeout)
	askTimeout = 500 * time.Millisecond

	srv := authServer(t, ServerConfig{})
	auth := bearer(newKey(t, srv, "boss", webauth.Admin))
	require.NoError(t, servers.Open(srv.cfg.ConfigDir).Add(servers.Server{Name: "home-server", Address: other.URL, Key: "other-key"}))

	add := func(address, key, name string) string {
		return jsonBody(t, map[string]string{"address": address, "key": key, "name": name})
	}
	for _, tc := range []struct {
		method, target, body string
		status               int
		code                 string
	}{
		{"POST", "/api/servers", add(other.URL, "wrong-key", "lab"), 502, "wrong_key"},
		{"POST", "/api/servers", add(closedAddress(t), "k", "lab"), 502, "no_answer"},
		{"POST", "/api/servers", add(slow, "k", "lab"), 502, "no_answer"},
		{"POST", "/api/servers", add(html, "k", "lab"), 502, "not_actr"},
		{"POST", "/api/servers", add(old, "k", "lab"), 502, "too_old"},
		{"POST", "/api/servers", add(redirect, "other-key", "lab"), 502, "not_actr"},
		{"POST", "/api/servers", add(other.URL, "other-key", ""), 409, "name_taken"},
		{"POST", "/api/servers", add(other.URL, "other-key", "host"), 409, "name_taken"},
		{"POST", "/api/servers", add(other.URL, "other-key", "No Such"), 400, "bad_name"},
		{"POST", "/api/servers", add(other.URL+"/history", "k", ""), 400, "bad_address"},
		{"POST", "/api/servers", add(other.URL, "", ""), 400, "key_needed"},
		{"POST", "/api/servers", `{"key":"other-key"`, 400, ""},
		{"PUT", "/api/servers/nope", `{}`, 404, "unknown_server"},
		{"PUT", "/api/servers/home-server", `{"name":"host"}`, 409, "name_taken"},
		{"PUT", "/api/servers/home-server", `{"key":"wrong-key"}`, 502, "wrong_key"},
		{"DELETE", "/api/servers/nope", "", 404, "unknown_server"},
	} {
		rec := serve(t, srv, call{method: tc.method, target: tc.target, body: tc.body, header: auth})
		var body errorResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
		assert.Equal(t, tc.status, rec.Code, "%s %s", tc.code, body.Error)
		assert.Equal(t, tc.code, body.Code, body.Error)
		assert.NotContains(t, rec.Body.String(), "-key\"")
	}
	list, err := servers.Open(srv.cfg.ConfigDir).List()
	require.NoError(t, err)
	assert.Equal(t, []servers.Server{{Name: "home-server", Address: other.URL, Key: "other-key"}}, list)

	// A damaged file is an error of this server, and its content stays out of the answer.
	require.NoError(t, os.WriteFile(filepath.Join(srv.cfg.ConfigDir, "servers.yaml"), []byte("servers: other-key"), 0o600))
	rec := serve(t, srv, call{method: "GET", target: "/api/servers", header: auth})
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "other-key")
}

func TestServersRoutes_NoConfigDir(t *testing.T) {
	srv := NewServer(ServerConfig{AuthToken: "own-key", DaemonController: &mockDaemonController{statusStr: "running"}})
	for _, pattern := range serverAndKeyRoutes[:4] {
		method, target := split(pattern)
		rec := serve(t, srv, call{method: method, target: target, header: bearer("own-key")})
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, pattern)
	}
}
