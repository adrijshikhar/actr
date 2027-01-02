package web

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/servers"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const savedKey = "other-key"

// proxyServer is a server under test that has saved otherURL as "home-server".
func proxyServer(t *testing.T, cfg ServerConfig, otherURL string) (*Server, string) {
	t.Helper()
	srv := authServer(t, cfg)
	require.NoError(t, servers.Open(srv.cfg.ConfigDir).Add(servers.Server{Name: "home-server", Address: otherURL, Key: savedKey}))
	return srv, newKey(t, srv, "boss", webauth.Admin)
}

func fakeOther(t *testing.T, h http.HandlerFunc) string {
	t.Helper()
	other := httptest.NewServer(h)
	t.Cleanup(other.Close)
	return other.URL
}

// openStream returns once the status line of a real request has arrived.
func openStream(t *testing.T, url string, header map[string]string, cookie *http.Cookie) (*http.Response, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	require.NoError(t, err)
	for name, value := range header {
		req.Header.Set(name, value)
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp, cancel
}

// streamingOther sends one event and waits; done closes when its request ends.
func streamingOther(t *testing.T) (url string, done chan struct{}) {
	t.Helper()
	done = make(chan struct{})
	return fakeOther(t, func(w http.ResponseWriter, r *http.Request) {
		defer close(done)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, "data: one\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}), done
}

func readEvent(t *testing.T, resp *http.Response) {
	t.Helper()
	got := make(chan string, 1)
	go func() {
		buf := make([]byte, len("data: one\n\n"))
		_, _ = io.ReadFull(resp.Body, buf)
		got <- string(buf)
	}()
	select {
	case event := <-got:
		require.Equal(t, "data: one\n\n", event)
	case <-time.After(time.Second):
		t.Fatal("no event within a second")
	}
}

func wait(t *testing.T, done <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal(what)
	}
}

func TestProxy_EveryAPIRoute(t *testing.T) {
	other := authServer(t, ServerConfig{PublicURL: "https://b.example", Name: "home-server"})
	otherKey := newKey(t, other, "theirs", webauth.Admin)
	otherWeb := httptest.NewServer(other)
	t.Cleanup(otherWeb.Close)
	t.Cleanup(func() { _ = other.Stop() })
	srv, key := proxyServer(t, ServerConfig{}, otherWeb.URL)
	saved := servers.Open(srv.cfg.ConfigDir)
	require.NoError(t, saved.Remove("home-server"))
	require.NoError(t, saved.Add(servers.Server{Name: "home-server", Address: otherWeb.URL, Key: otherKey}))
	front := httptest.NewServer(srv)
	t.Cleanup(front.Close)

	for pattern := range wantRoles {
		method, target := split(pattern)
		through := "/servers/home-server" + target
		switch {
		case target == "/api/login" || target == "/api/logout" || target == "/api/servers" || strings.HasPrefix(target, "/api/servers/"):
			rec := serve(t, srv, call{method: method, target: through, header: bearer(key)})
			assert.Equal(t, http.StatusNotFound, rec.Code, pattern)
		case strings.HasSuffix(target, "/stream"):
			resp, cancel := openStream(t, front.URL+through, bearer(key), nil) //nolint:bodyclose // openStream closes it
			assert.Equal(t, http.StatusOK, resp.StatusCode, pattern)
			assert.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"), pattern)
			assert.Equal(t, "no", resp.Header.Get("X-Accel-Buffering"), pattern)
			cancel()
		default:
			rec := serve(t, srv, call{method: method, target: through, header: bearer(key), body: "{}"})
			assert.NotContains(t, []int{http.StatusUnauthorized, http.StatusBadGateway}, rec.Code, pattern+" "+rec.Body.String())
		}
	}
}

func TestProxy_NeedsLogin(t *testing.T) {
	seen := 0
	url := fakeOther(t, func(http.ResponseWriter, *http.Request) { seen++ })
	srv, key := proxyServer(t, ServerConfig{}, url)
	_, cookie := logIn(t, srv, key)

	for _, target := range []string{"/servers/home-server/api/status", "/servers/nope/api/status", "/servers/home-server/api/../x"} {
		rec := serve(t, srv, call{method: "GET", target: target})
		assert.Equal(t, http.StatusUnauthorized, rec.Code, target)
		assert.Contains(t, rec.Body.String(), `"login_local"`, target)
		assert.Equal(t, http.StatusUnauthorized, serve(t, srv, call{method: "GET", target: target, cookie: cookie}).Code, target)
	}
	header := bearer(newKey(t, srv, "watch", webauth.Observer))
	assert.Equal(t, http.StatusForbidden, serve(t, srv, call{method: "GET", target: "/servers/home-server/api/status", header: header}).Code)

	foreign := bearer(key)
	foreign["Origin"] = "https://b.example"
	for _, target := range []string{"/servers/home-server/api/service/stop", "/servers%2Fhome-server/api/service/stop"} {
		rec := serve(t, srv, call{method: "POST", target: target, header: foreign})
		assert.Equal(t, http.StatusForbidden, rec.Code, target)
		assert.Contains(t, rec.Body.String(), "cross-origin", target)
	}
	rec := serve(t, srv, call{method: "GET", target: "/servers/home-server/api/status", host: "b.example", header: bearer(key)})
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "invalid host")
	assert.Zero(t, seen)
}

func TestProxy_RefusedPaths(t *testing.T) {
	seen := 0
	url := fakeOther(t, func(http.ResponseWriter, *http.Request) { seen++ })
	srv, key := proxyServer(t, ServerConfig{}, url)

	rec := serve(t, srv, call{method: "GET", target: "/servers/nope/api/status", header: bearer(key)})
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), `"unknown_server"`)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

	for _, target := range []string{
		"/servers/", "/servers/home-server", "/servers/home-server/", "/servers/home-server/api",
		"/servers/home-server/x", "/servers//api/status", "/servers/home-server//api/status",
		"/servers/home-server/api//status", "/servers/home-server/api/./status",
		"/servers/home-server/api/../x", "/servers/home-server/api/%2e%2e/x",
		"/servers/home-server/api/runs/..%2F..%2Fx",
		"/servers/home-server/servers/x/api/status", "/servers/home%2Dserver/api/status",
		"/servers/home-server%2Fapi/status", "/servers%2Fhome-server/api/status",
		"/servers/home-server/%61pi/status",
		"/servers/home-server/api/login", "/servers/home-server/api/login/",
		"/servers/home-server/api/%6Cogin", "/servers/home-server/api/logout",
		"/servers/home-server/api/servers", "/servers/home-server/api/servers/x",
		"/servers/home-server/api/servers%2Fx",
	} {
		rec := serve(t, srv, call{method: "GET", target: target, header: bearer(key)})
		assert.Equal(t, http.StatusNotFound, rec.Code, target)
		assert.Contains(t, rec.Body.String(), `"not_found"`, target)
	}
	assert.Zero(t, seen)

	// A double slash in front is not passed on; the mux only sends the browser to the clean path.
	rec = serve(t, srv, call{method: "GET", target: "//servers/home-server/api/status"})
	assert.Equal(t, "/servers/home-server/api/status", rec.Header().Get("Location"))
	assert.Zero(t, seen)
}

func TestProxy_HeadersBothWays(t *testing.T) {
	var got http.Header
	url := fakeOther(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Clone()
		w.Header().Set("Set-Cookie", "early=1")
		w.WriteHeader(http.StatusEarlyHints)
		w.Header().Set("Set-Cookie", "a=b")
		w.Header().Set("X-Other", "1")
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "3")
		_, _ = io.WriteString(w, `{}`)
		w.Header().Set(http.TrailerPrefix+"X-Trailer", "1")
	})
	srv, key := proxyServer(t, ServerConfig{}, url)
	proof, cookie := logIn(t, srv, key)
	front := httptest.NewServer(srv)
	t.Cleanup(front.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, front.URL+"/servers/home-server/api/update/check", strings.NewReader("{}"))
	require.NoError(t, err)
	sent := map[string]string{
		"Accept": "application/json", "Content-Type": "application/json", "Last-Event-ID": "7",
		"X-Actr-Web": "1", "Origin": front.URL, "X-Mine": "1", "Authorization": "Basic mine",
		"X-Actr-Session": proof["X-Actr-Session"], "Te": "trailers",
	}
	for name, value := range sent {
		req.Header.Set(name, value)
	}
	req.AddCookie(cookie)
	// the cookie name belongs to the port of the configured server
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	_, err = io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode)

	assert.Equal(t, "Bearer "+savedKey, got.Get("Authorization"))
	for name := range got {
		assert.Contains(t, []string{"Accept", "Authorization", "Content-Length", "Content-Type", "Last-Event-Id", "X-Actr-Web"}, name)
	}
	assert.Equal(t, "7", got.Get("Last-Event-ID"))
	assert.Equal(t, "3", resp.Header.Get("Retry-After"))
	assert.Equal(t, "nosniff", resp.Header.Get("X-Content-Type-Options"))
	assert.Empty(t, resp.Header.Get("Set-Cookie"))
	assert.Empty(t, resp.Header.Get("X-Other"))
	assert.Empty(t, resp.Trailer)
}

func TestProxy_AnswerRules(t *testing.T) {
	status, contentType := 0, ""
	url := fakeOther(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			t.Error("redirect followed")
		}
		w.Header().Set("Location", "/moved")
		w.Header().Set("Content-Type", contentType)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"error":"from there"}`)
	})
	srv, key := proxyServer(t, ServerConfig{}, url)
	const json, html = "application/json; charset=utf-8", "text/html"

	for _, tc := range []struct {
		status       int
		contentType  string
		want         int
		body, reason string
	}{
		{200, html, 502, `"bad_answer"`, "page"},
		{200, "", 502, `"bad_answer"`, "no type"},
		{302, json, 502, `"bad_answer"`, "redirect"},
		{401, json, 502, `"wrong_key"`, "key refused"},
		{403, json, 403, "from there", "role"},
		{409, json, 409, "from there", "conflict"},
		{500, json, 500, "from there", "error"},
	} {
		status, contentType = tc.status, tc.contentType
		rec := serve(t, srv, call{method: "GET", target: "/servers/home-server/api/status", header: bearer(key)})
		assert.Equal(t, tc.want, rec.Code, tc.reason)
		assert.Contains(t, rec.Body.String(), tc.body, tc.reason)
		assert.Empty(t, rec.Header().Get("Location"), tc.reason)
		assert.NotContains(t, rec.Body.String(), savedKey, tc.reason)
	}

	closed := httptest.NewServer(http.NotFoundHandler())
	closed.Close()
	require.NoError(t, servers.Open(srv.cfg.ConfigDir).Add(servers.Server{Name: "gone", Address: closed.URL, Key: savedKey}))
	rec := serve(t, srv, call{method: "GET", target: "/servers/gone/api/status", header: bearer(key)})
	assert.Equal(t, http.StatusBadGateway, rec.Code)
	assert.Contains(t, rec.Body.String(), `"no_answer"`)
	assert.NotContains(t, rec.Body.String(), savedKey)
}

func TestProxy_EncodedRunID(t *testing.T) {
	var path, query string
	url := fakeOther(t, func(w http.ResponseWriter, r *http.Request) {
		path, query = r.URL.EscapedPath(), r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
	})
	srv, key := proxyServer(t, ServerConfig{}, url)

	rec := serve(t, srv, call{method: "GET", target: "/servers/home-server/api/runs/a%2Fb?tail=5&q=x%20y", header: bearer(key)})
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "/api/runs/a%2Fb", path)
	assert.Equal(t, "tail=5&q=x%20y", query)
}

func TestProxy_StreamArrivesAndEndsOnStop(t *testing.T) {
	url, done := streamingOther(t)
	srv, key := proxyServer(t, ServerConfig{}, url)
	require.NoError(t, srv.Start(t.Context()))

	resp, _ := openStream(t, "http://"+srv.Addr()+"/servers/home-server/api/metrics/stream", bearer(key), nil) //nolint:bodyclose // openStream closes it
	readEvent(t, resp)

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		assert.NoError(t, srv.Stop())
	}()
	wait(t, stopped, "Stop did not return")
	wait(t, done, "the other server's stream is still open")
}

func TestProxy_StreamEndsWithClientAndLogin(t *testing.T) {
	for name, end := range map[string]func(*Server, *http.Cookie, context.CancelFunc) error{
		"client goes": func(_ *Server, _ *http.Cookie, cancel context.CancelFunc) error { cancel(); return nil },
		"logout":      func(s *Server, c *http.Cookie, _ context.CancelFunc) error { return s.auth.LogOut(c.Value) },
	} {
		t.Run(name, func(t *testing.T) {
			url, done := streamingOther(t)
			srv, key := proxyServer(t, ServerConfig{}, url)
			srv.streamRecheck = 20 * time.Millisecond
			front := httptest.NewServer(srv)
			t.Cleanup(front.Close)
			proof, cookie := logIn(t, srv, key)

			resp, cancel := openStream(t, front.URL+"/servers/home-server/api/metrics/stream", proof, cookie) //nolint:bodyclose // openStream closes it
			readEvent(t, resp)
			select {
			case <-done:
				t.Fatal("stream ended while the login was good")
			case <-time.After(100 * time.Millisecond):
			}
			require.NoError(t, end(srv, cookie, cancel))
			if name == "logout" {
				_, err := io.Copy(io.Discard, resp.Body)
				assert.NoError(t, err)
			}
			wait(t, done, "the other server's stream is still open")
		})
	}
}

// shortLimits shortens the time limits of the proxy for one test.
func shortLimits(t *testing.T) {
	t.Helper()
	get, other := proxyGetTimeout, proxyTimeout
	proxyGetTimeout, proxyTimeout = 100*time.Millisecond, time.Second
	t.Cleanup(func() { proxyGetTimeout, proxyTimeout = get, other })
}

func TestProxy_TimeLimits(t *testing.T) {
	shortLimits(t)
	url := fakeOther(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/status":
			<-r.Context().Done()
		case "/api/runs":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"runs":`)
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		case "/api/update/check":
			time.Sleep(200 * time.Millisecond) // longer than a GET may take
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{}`)
		default:
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: one\n\n")
			w.(http.Flusher).Flush()
			time.Sleep(1200 * time.Millisecond) // longer than every limit
			_, _ = io.WriteString(w, "data: two\n\n")
		}
	})
	srv, key := proxyServer(t, ServerConfig{}, url)
	front := httptest.NewServer(srv)
	t.Cleanup(front.Close)
	base := front.URL + "/servers/home-server/api/"

	resp, _ := openStream(t, base+"status", bearer(key), nil) //nolint:bodyclose // openStream closes it
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, http.StatusBadGateway, resp.StatusCode)
	assert.Contains(t, string(body), `"no_answer"`)

	resp, _ = openStream(t, base+"runs", bearer(key), nil) //nolint:bodyclose // openStream closes it
	started := time.Now()
	_, err = io.ReadAll(resp.Body)
	require.Error(t, err)
	assert.Less(t, time.Since(started), 10*time.Second)

	rec := serve(t, srv, call{method: "POST", target: "/servers/home-server/api/update/check", header: bearer(key), body: "{}"})
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	resp, _ = openStream(t, base+"metrics/stream", bearer(key), nil) //nolint:bodyclose // openStream closes it
	body, err = io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "data: one\n\ndata: two\n\n", string(body))
}
