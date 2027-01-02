package web

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var wantRoles = map[string]webauth.Role{
	"GET /api/health":                 "",
	"POST /api/login":                 "",
	"POST /api/logout":                webauth.Observer,
	"GET /api/name":                   webauth.Observer,
	"GET /api/status":                 webauth.Observer,
	"GET /api/runners":                webauth.Observer,
	"GET /api/runner-events":          webauth.Observer,
	"GET /api/runner-events/stream":   webauth.Observer,
	"GET /api/daemon-log":             webauth.Observer,
	"GET /api/daemon-log/stream":      webauth.Observer,
	"GET /api/runs":                   webauth.Observer,
	"GET /api/runs/{id}":              webauth.Observer,
	"GET /api/runs/{id}/logs":         webauth.Observer,
	"GET /api/runs/{id}/logs/stream":  webauth.Observer,
	"GET /api/runs/{id}/metrics":      webauth.Observer,
	"GET /api/metrics/current":        webauth.Observer,
	"GET /api/metrics/stream":         webauth.Observer,
	"GET /api/metrics/history":        webauth.Observer,
	"GET /api/secrets":                webauth.Admin,
	"POST /api/secrets":               webauth.Admin,
	"DELETE /api/secrets/{key}":       webauth.Admin,
	"GET /api/service":                webauth.Observer,
	"POST /api/service/start":         webauth.Admin,
	"POST /api/service/stop":          webauth.Admin,
	"GET /api/storage":                webauth.Observer,
	"POST /api/storage/cleanup":       webauth.Admin,
	"GET /api/storage/limits":         webauth.Observer,
	"GET /api/storage/limits/preview": webauth.Observer,
	"PUT /api/storage/limits":         webauth.Admin,
	"GET /api/update":                 webauth.Observer,
	"POST /api/update/check":          webauth.Admin,
	"POST /api/update/install":        webauth.Admin,
	"DELETE /api/update/install":      webauth.Admin,
	"PUT /api/update/policy":          webauth.Admin,
	"GET /api/servers":                webauth.Admin,
	"POST /api/servers":               webauth.Admin,
	"PUT /api/servers/{name}":         webauth.Admin,
	"DELETE /api/servers/{name}":      webauth.Admin,
	"GET /api/keys":                   webauth.Admin,
	"POST /api/keys":                  webauth.Admin,
	"POST /api/keys/{name}/rotate":    webauth.Admin,
	"DELETE /api/keys/{name}":         webauth.Admin,
}

// authServer has fakes for everything that would reach this computer's service.
func authServer(t *testing.T, cfg ServerConfig) *Server {
	t.Helper()
	if cfg.ConfigDir == "" {
		cfg.ConfigDir = t.TempDir()
	}
	cfg.DaemonController = &mockDaemonController{statusStr: "running"}
	cfg.RunStore = &mockRunStore{}
	cfg.RunnerEvents = runnerEventTestStore(t)
	cfg.EventSubscriber = &mockEventSubscriber{}
	return NewServer(cfg)
}

func newKey(t *testing.T, srv *Server, name string, role webauth.Role) string {
	t.Helper()
	key, err := srv.auth.CreateKey(name, role, 0)
	require.NoError(t, err)
	return key
}

type call struct {
	method, target, body, host string
	header                     map[string]string
	cookie                     *http.Cookie
}

func serve(t *testing.T, srv *Server, c call) *httptest.ResponseRecorder {
	t.Helper()
	if c.host == "" {
		c.host = "127.0.0.1:18490"
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if strings.HasSuffix(c.target, "/stream") {
		cancel() // a stream that is let in returns at once
	}
	req := httptest.NewRequestWithContext(ctx, c.method, "http://"+c.host+c.target, strings.NewReader(c.body))
	for name, value := range c.header {
		req.Header.Set(name, value)
	}
	if c.cookie != nil {
		req.AddCookie(c.cookie)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

func bearer(key string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + key}
}

// split turns a route pattern into a method and a request path.
func split(pattern string) (method, target string) {
	method, target, _ = strings.Cut(pattern, " ")
	return method, strings.NewReplacer("{id}", "x", "{key}", "x", "{name}", "x").Replace(target)
}

func TestRoutesHaveTheirRole(t *testing.T) {
	assert.Equal(t, wantRoles, authServer(t, ServerConfig{}).roles)
}

func TestEveryRouteNeedsLogin(t *testing.T) {
	srv := authServer(t, ServerConfig{Host: "127.0.0.1", PublicURL: "https://a.example"})
	for pattern, min := range wantRoles {
		if min == "" {
			continue
		}
		method, target := split(pattern)
		rec := serve(t, srv, call{method: method, target: target})
		assert.Equal(t, http.StatusUnauthorized, rec.Code, pattern)
		assert.JSONEq(t, `{"error":"unauthorized","code":"login_key"}`, rec.Body.String(), pattern)
	}
	assert.Equal(t, http.StatusUnauthorized, serve(t, srv, call{method: "GET", target: "/api/nothing"}).Code)
}

func TestNoLoginOnPlainLocalServer(t *testing.T) {
	srv := authServer(t, ServerConfig{Host: "127.0.0.1"})
	assert.Equal(t, http.StatusOK, serve(t, srv, call{method: "POST", target: "/api/service/start"}).Code)
	assert.Contains(t, serve(t, srv, call{method: "GET", target: "/api/name"}).Body.String(), `"role":"admin"`)
}

func TestRolesAreEnforced(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	observer := bearer(newKey(t, srv, "watch", webauth.Observer))
	admin := bearer(newKey(t, srv, "boss", webauth.Admin))

	assert.Equal(t, http.StatusOK, serve(t, srv, call{method: "GET", target: "/api/status", header: observer}).Code)
	rec := serve(t, srv, call{method: "GET", target: "/api/secrets", header: observer})
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.JSONEq(t, `{"error":"this key may only look","code":"role"}`, rec.Body.String())

	for pattern, min := range wantRoles {
		method, target := split(pattern)
		if min == "" {
			continue
		}
		if method != "GET" && pattern != "POST /api/logout" {
			assert.Equal(t, http.StatusForbidden, serve(t, srv, call{method: method, target: target, header: observer}).Code, pattern)
		}
		code := serve(t, srv, call{method: method, target: target, header: admin}).Code
		assert.NotContains(t, []int{http.StatusUnauthorized, http.StatusForbidden}, code, pattern)
	}
}

func TestUnknownRouteNeedsAdmin(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	srv.mux.HandleFunc("GET /api/x", func(w http.ResponseWriter, r *http.Request) {})
	observer := bearer(newKey(t, srv, "watch", webauth.Observer))
	admin := bearer(newKey(t, srv, "boss", webauth.Admin))

	assert.Equal(t, http.StatusForbidden, serve(t, srv, call{method: "GET", target: "/api/x", header: observer}).Code)
	assert.Equal(t, http.StatusOK, serve(t, srv, call{method: "GET", target: "/api/x", header: admin}).Code)
	assert.Equal(t, http.StatusNotFound, serve(t, srv, call{method: "GET", target: "/api/nothing", header: observer}).Code)
}

func TestProxyThatRewritesHost(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://A.example:443"})
	key := newKey(t, srv, "boss", webauth.Admin)
	login := func(host, origin string) int {
		return serve(t, srv, call{method: "POST", target: "/api/login", body: `{"key":"` + key + `"}`, host: host, header: map[string]string{"Origin": origin}}).Code
	}
	assert.Equal(t, http.StatusOK, login("127.0.0.1:18490", "https://a.example"))
	assert.Equal(t, http.StatusForbidden, login("127.0.0.1:18490", "https://b.example"))
	assert.Equal(t, http.StatusForbidden, login("127.0.0.1:18490", "http://a.example"))
	assert.Equal(t, http.StatusForbidden, login("b.example", "https://a.example"))
	assert.Equal(t, http.StatusOK, login("a.example", "https://a.example"))

	// The GET handlers that check the origin themselves accept it too.
	header := bearer(key)
	header["Origin"] = "https://a.example"
	assert.Equal(t, http.StatusOK, serve(t, srv, call{method: "GET", target: "/api/runner-events", header: header}).Code)
}

func TestProxyWithoutPublicURL(t *testing.T) {
	srv := authServer(t, ServerConfig{Host: "127.0.0.1", Port: 18490, AuthToken: "t"})
	login := func(fetchSite string) int {
		header := map[string]string{"Origin": "https://a.example"}
		if fetchSite != "" {
			header["Sec-Fetch-Site"] = fetchSite
		}
		return serve(t, srv, call{method: "POST", target: "/api/login", body: `{"key":"t"}`, header: header}).Code
	}
	assert.Equal(t, http.StatusOK, login("same-origin"))
	assert.Equal(t, http.StatusForbidden, login(""))
	assert.Equal(t, http.StatusForbidden, login("cross-site"))
}

func TestForeignOriginRefusedOnEveryChange(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	header := bearer(newKey(t, srv, "boss", webauth.Admin))
	header["Origin"] = "https://b.example"
	for pattern := range wantRoles {
		method, target := split(pattern)
		if method == "GET" {
			continue
		}
		rec := serve(t, srv, call{method: method, target: target, header: header})
		assert.Equal(t, http.StatusForbidden, rec.Code, pattern)
		assert.Contains(t, rec.Body.String(), "cross-origin", pattern)
	}
}

func TestStreamEndsWhenKeyIsRevoked(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	srv.streamRecheck = 20 * time.Millisecond
	web := httptest.NewServer(srv)
	defer web.Close()

	key := newKey(t, srv, "boss", webauth.Admin)
	other := newKey(t, srv, "other", webauth.Admin)
	proof, cookie := logIn(t, srv, other)

	for name, tc := range map[string]struct {
		header map[string]string
		cookie *http.Cookie
		end    func() error
	}{
		"revoked key": {header: bearer(key), end: func() error { return srv.auth.RevokeKey("boss") }},
		"logout":      {header: proof, cookie: cookie, end: func() error { return srv.auth.LogOut(cookie.Value) }},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, web.URL+"/api/metrics/stream", nil)
			require.NoError(t, err)
			for header, value := range tc.header {
				req.Header.Set(header, value)
			}
			if tc.cookie != nil {
				req.AddCookie(tc.cookie)
			}
			resp, err := web.Client().Do(req)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			require.Equal(t, http.StatusOK, resp.StatusCode)

			ended := make(chan error, 1)
			go func() {
				_, err := io.Copy(io.Discard, resp.Body)
				ended <- err
			}()
			select {
			case err := <-ended:
				t.Fatalf("stream ended while the login was good: %v", err)
			case <-time.After(100 * time.Millisecond):
			}
			require.NoError(t, tc.end())
			select {
			case err := <-ended:
				assert.NoError(t, err)
			case <-time.After(time.Second):
				t.Fatal("stream still open")
			}
		})
	}
}

func startLog(t *testing.T, cfg ServerConfig) string {
	t.Helper()
	srv := authServer(t, cfg)
	var buf bytes.Buffer
	logger.Init(false, &buf)
	t.Cleanup(func() { logger.Init(false, os.Stderr) })
	require.NoError(t, srv.Start(t.Context()))
	require.NoError(t, srv.Stop())
	return buf.String()
}

func TestStartWithoutKeyLogsWhatToRun(t *testing.T) {
	const noKey = "actr keys create main --role admin"
	const open = "others in this network can read your access key"

	out := startLog(t, ServerConfig{Host: "0.0.0.0"})
	assert.Contains(t, out, noKey)
	assert.Contains(t, out, open)

	out = startLog(t, ServerConfig{Host: "0.0.0.0", AuthToken: "t", AllowHTTP: true})
	assert.NotContains(t, out, noKey)
	assert.NotContains(t, out, open)

	out = startLog(t, ServerConfig{Host: "127.0.0.1"})
	assert.NotContains(t, out, noKey)
	assert.NotContains(t, out, open)
}

func TestStartOnBracketedIPv6Host(t *testing.T) {
	for _, host := range []string{"::1", "[::1]"} {
		srv := authServer(t, ServerConfig{Host: host})
		assert.Equal(t, "[::1]:0", srv.Addr())
		require.NoError(t, srv.Start(t.Context()), host)
		require.NoError(t, srv.Stop())
	}
}

func TestConfiguredLoopbackAddressIsAnAllowedHost(t *testing.T) {
	srv := authServer(t, ServerConfig{Host: "127.0.0.2"})
	get := func(host string) int {
		return serve(t, srv, call{method: "GET", target: "/api/health", host: host}).Code
	}
	assert.Equal(t, http.StatusOK, get("127.0.0.2:18490"))
	assert.Equal(t, http.StatusForbidden, get("127.0.0.3:18490"))
	assert.Equal(t, http.StatusForbidden, get("b.example"))
}

func TestHealthSaysUnencrypted(t *testing.T) {
	health := func(cfg ServerConfig) string {
		return serve(t, authServer(t, cfg), call{method: "GET", target: "/api/health"}).Body.String()
	}
	assert.JSONEq(t, `{"ok":true,"unencrypted":true}`, health(ServerConfig{Host: "0.0.0.0"}))
	assert.JSONEq(t, `{"ok":true}`, health(ServerConfig{Host: "0.0.0.0", AllowHTTP: true}))
	assert.JSONEq(t, `{"ok":true}`, health(ServerConfig{}))
}

func TestSessionCookieFollowsPublicURL(t *testing.T) {
	name := func(cfg ServerConfig) string { return authServer(t, cfg).sessionCookieName() }
	assert.Equal(t, "actr_session_443", name(ServerConfig{Port: 18490, PublicURL: "https://a.example"}))
	assert.Equal(t, "actr_session_8443", name(ServerConfig{Port: 18490, PublicURL: "https://a.example:8443"}))
	assert.Equal(t, "actr_session_18490", name(ServerConfig{Port: 18490}))
}

func TestLoginLinkKeepsPathEscaped(t *testing.T) {
	srv := authServer(t, ServerConfig{AuthToken: "t"})
	for target, want := range map[string]string{
		"/a%23b?token=t":      "/a%23b#login=",
		"/a%3Fb?token=t&x=1":  "/a%3Fb?x=1#login=",
		"/%2F%2Fhost?token=t": "/host#login=",
		"/%5C%5Chost?token=t": "/#login=",
		"/a%0Ab?token=t":      "/#login=",
	} {
		location := serve(t, srv, call{method: "GET", target: target}).Header().Get("Location")
		assert.True(t, strings.HasPrefix(location, want), "%s: %s", target, location)
	}
}

func TestStartWithOnlyExpiredKeysLogsWhatToRun(t *testing.T) {
	dir := t.TempDir()
	_, err := webauth.Open(dir, "").CreateKey("old", webauth.Admin, time.Nanosecond)
	require.NoError(t, err)
	assert.Contains(t, startLog(t, ServerConfig{Host: "0.0.0.0", ConfigDir: dir}), "actr keys create main --role admin")
}
