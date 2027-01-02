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

	"github.com/adrijshikhar/actr/internal/filelock"
	"github.com/adrijshikhar/actr/internal/servers"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var serverAndKeyRoutes = []string{
	"GET /api/servers", "POST /api/servers", "PUT /api/servers/{name}", "DELETE /api/servers/{name}",
	"GET /api/keys", "POST /api/keys", "POST /api/keys/{name}/rotate", "DELETE /api/keys/{name}",
}

// otherServer is a second actr server; the string is an admin key of it.
func otherServer(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	srv := authServer(t, ServerConfig{PublicURL: "https://b.example", Name: "home-server"})
	other := httptest.NewServer(srv)
	t.Cleanup(other.Close)
	return other, newKey(t, srv, "theirs", webauth.Admin)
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

func TestServersRoutes_NeedLoginWhenRemote(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	for _, pattern := range serverAndKeyRoutes {
		method, target := split(pattern)
		rec := serve(t, srv, call{method: method, target: target})
		assert.Equal(t, http.StatusUnauthorized, rec.Code, pattern)
		assert.Contains(t, rec.Body.String(), `"code":"login_key"`, pattern)
	}
}

func TestServersRoutes_AddEditRemove(t *testing.T) {
	other, otherKey := otherServer(t)
	srv := authServer(t, ServerConfig{})
	auth := bearer(newKey(t, srv, "boss", webauth.Admin))
	do := func(method, target, body string, wantCode int, want string) {
		t.Helper()
		rec := serve(t, srv, call{method: method, target: target, body: body, header: auth})
		assert.Equal(t, wantCode, rec.Code, rec.Body.String())
		assert.JSONEq(t, want, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), otherKey)
	}
	saved := func(name, address, role string) string {
		return jsonBody(t, map[string]string{"name": name, "address": address, "role": role})
	}

	do("GET", "/api/servers", "", 200, `{"servers":[]}`)
	do("POST", "/api/servers", jsonBody(t, map[string]string{"address": " " + other.URL + "/ ", "key": " " + otherKey + "\n"}),
		200, saved("home-server", other.URL, "admin"))
	do("GET", "/api/servers", "", 200, jsonBody(t, map[string]any{
		"servers": []map[string]string{{"name": "home-server", "address": other.URL}},
	}))
	do("PUT", "/api/servers/home-server", `{"key":"`+otherKey+`"}`, 200, saved("home-server", other.URL, "admin"))

	other.Close()
	do("PUT", "/api/servers/home-server", jsonBody(t, map[string]string{"name": "lab", "address": other.URL}),
		200, saved("lab", other.URL, ""))
	do("PUT", "/api/servers/lab", `{"address":"192.0.2.1"}`, 400, `{"error":"a new address needs its access key","code":"key_needed"}`)
	got, err := servers.Open(srv.cfg.ConfigDir).Get("lab")
	require.NoError(t, err)
	assert.Equal(t, otherKey, got.Key)
	do("DELETE", "/api/servers/lab", "", 200, `{"name":"lab"}`)
	do("GET", "/api/servers", "", 200, `{"servers":[]}`)
}

func TestServersRoutes_Errors(t *testing.T) {
	other, otherKey := otherServer(t)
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
	require.NoError(t, servers.Open(srv.cfg.ConfigDir).Add(servers.Server{Name: "home-server", Address: other.URL, Key: otherKey}))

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
		{"POST", "/api/servers", add(redirect, otherKey, "lab"), 502, "not_actr"},
		{"POST", "/api/servers", add(other.URL, otherKey, ""), 409, "name_taken"},
		{"POST", "/api/servers", add(other.URL, otherKey, "host"), 409, "name_taken"},
		{"POST", "/api/servers", add(other.URL, otherKey, "No Such"), 400, "bad_name"},
		{"POST", "/api/servers", add(other.URL+"/history", "k", ""), 400, "bad_address"},
		{"POST", "/api/servers", add(other.URL, "", ""), 400, "key_needed"},
		{"POST", "/api/servers", `{"key":"` + otherKey + `"`, 400, ""},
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
		assert.NotContains(t, rec.Body.String(), otherKey)
	}
	list, err := servers.Open(srv.cfg.ConfigDir).List()
	require.NoError(t, err)
	assert.Equal(t, []servers.Server{{Name: "home-server", Address: other.URL, Key: otherKey}}, list)

	// A damaged file is an error of this server, and its content stays out of the answer.
	require.NoError(t, os.WriteFile(filepath.Join(srv.cfg.ConfigDir, "servers.yaml"), []byte("servers: "+otherKey), 0o600))
	rec := serve(t, srv, call{method: "GET", target: "/api/servers", header: auth})
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), otherKey)
}

func TestServersRoutes_NoConfigDir(t *testing.T) {
	srv := NewServer(ServerConfig{DaemonController: &mockDaemonController{statusStr: "running"}})
	own := newKey(t, srv, "boss", webauth.Admin)
	for _, pattern := range serverAndKeyRoutes[:4] {
		method, target := split(pattern)
		rec := serve(t, srv, call{method: method, target: target, header: bearer(own)})
		assert.Equal(t, http.StatusServiceUnavailable, rec.Code, pattern)
	}
}

func TestServerUpdate_RenameKeepsKeyChangedMeanwhile(t *testing.T) {
	srv := authServer(t, ServerConfig{})
	auth := bearer(newKey(t, srv, "boss", webauth.Admin))
	dir := srv.cfg.ConfigDir
	require.NoError(t, servers.Open(dir).Add(servers.Server{Name: "lab", Address: "http://192.0.2.1:1", Key: "old-key"}))

	// Hold the lock of the store, so the rename waits while the key changes.
	lock, err := os.OpenFile(filepath.Join(dir, "servers.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	require.NoError(t, err)
	defer func() { _ = lock.Close() }()
	require.NoError(t, filelock.Lock(lock))
	done := make(chan *httptest.ResponseRecorder)
	go func() {
		done <- serve(t, srv, call{method: "PUT", target: "/api/servers/lab", body: `{"name":"den"}`, header: auth})
	}()
	time.Sleep(200 * time.Millisecond) // the request gets to the lock
	require.NoError(t, os.WriteFile(filepath.Join(dir, "servers.yaml"),
		[]byte("servers:\n  - name: lab\n    address: http://192.0.2.1:1\n    key: new-key\n"), 0o600))
	require.NoError(t, filelock.Unlock(lock))

	rec := <-done
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	got, err := servers.Open(dir).Get("den")
	require.NoError(t, err)
	assert.Equal(t, "new-key", got.Key)
}

func TestServersRoutes_NameAnswerMustBeJSON(t *testing.T) {
	url := fakeOther(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(`{"name":"lab","role":"admin"}`))
	})
	srv := authServer(t, ServerConfig{})
	auth := bearer(newKey(t, srv, "boss", webauth.Admin))
	rec := serve(t, srv, call{method: "POST", target: "/api/servers", body: jsonBody(t, map[string]string{"address": url, "key": "k"}), header: auth})
	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Contains(t, rec.Body.String(), `"not_actr"`)
}
