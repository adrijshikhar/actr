package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// logIn posts a key and returns the proof header and the session cookie.
func logIn(t *testing.T, srv *Server, key string) (map[string]string, *http.Cookie) {
	t.Helper()
	rec := serve(t, srv, call{method: "POST", target: "/api/login", body: `{"key":"` + key + `"}`})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct{ Proof, Role string }
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.NotEmpty(t, body.Proof)
	require.NotEmpty(t, body.Role)
	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	return map[string]string{"X-Actr-Session": body.Proof}, cookies[0]
}

func TestLoginSessionAndLogout(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	proof, cookie := logIn(t, srv, newKey(t, srv, "boss", webauth.Admin))
	assert.Equal(t, "actr_session_443", cookie.Name)

	status := func(header map[string]string, cookie *http.Cookie) int {
		return serve(t, srv, call{method: "GET", target: "/api/status", header: header, cookie: cookie}).Code
	}
	assert.Equal(t, http.StatusOK, status(proof, cookie))
	assert.Equal(t, http.StatusUnauthorized, status(nil, cookie))
	assert.Equal(t, http.StatusUnauthorized, status(proof, nil))

	rec := serve(t, srv, call{method: "POST", target: "/api/logout", header: proof, cookie: cookie})
	require.Equal(t, http.StatusOK, rec.Code)
	cleared := rec.Result().Cookies()
	require.Len(t, cleared, 1)
	assert.Equal(t, cookie.Name, cleared[0].Name)
	assert.Negative(t, cleared[0].MaxAge)
	assert.Equal(t, http.StatusUnauthorized, status(proof, cookie))
}

func TestLoginWithCodeFromToken(t *testing.T) {
	srv := authServer(t, ServerConfig{AuthToken: "t"})
	location := serve(t, srv, call{method: "GET", target: "/?token=t"}).Header().Get("Location")
	_, code, found := strings.Cut(location, "#login=")
	require.True(t, found, location)
	body := `{"code":"` + code + `"}`
	assert.Equal(t, http.StatusOK, serve(t, srv, call{method: "POST", target: "/api/login", body: body}).Code)
	assert.Equal(t, http.StatusUnauthorized, serve(t, srv, call{method: "POST", target: "/api/login", body: body}).Code)
}

func TestLoginBodyLimits(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	login := func(body string) *httptest.ResponseRecorder {
		return serve(t, srv, call{method: "POST", target: "/api/login", body: body})
	}
	for _, body := range []string{
		`{"key":"` + strings.Repeat("a", 5000) + `"}`,
		`{"key":"a"}` + strings.Repeat(" ", 5000),
		`{}`,
		`{"key":"a","code":"b"}`,
		`nonsense`,
	} {
		assert.Equal(t, http.StatusBadRequest, login(body).Code)
	}
	rec := login(`{"key":"wrong"}`)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.JSONEq(t, `{"error":"wrong key","code":"wrong_key"}`, rec.Body.String())
	assert.Empty(t, rec.Result().Cookies())
}

func TestWrongKeysSlowDown(t *testing.T) {
	srv := authServer(t, ServerConfig{PublicURL: "https://a.example"})
	key := newKey(t, srv, "boss", webauth.Admin)
	now := time.Now()
	srv.now = func() time.Time { return now }
	var slept []time.Duration
	srv.sleep = func(_ context.Context, d time.Duration) { slept = append(slept, d) }

	wrongBearer := func() {
		serve(t, srv, call{method: "GET", target: "/api/status", header: bearer("wrong")})
	}
	wrongLogin := func() {
		serve(t, srv, call{method: "POST", target: "/api/login", body: `{"key":"wrong"}`})
	}
	// No key at all is not a wrong key.
	serve(t, srv, call{method: "GET", target: "/api/status"})
	for range 10 {
		wrongBearer()
		wrongLogin()
	}
	assert.Empty(t, slept)
	wrongBearer()
	assert.Equal(t, []time.Duration{time.Second}, slept)
	wrongLogin()
	assert.Len(t, slept, 2)

	serve(t, srv, call{method: "GET", target: "/api/status", header: bearer(key)})
	logIn(t, srv, key)
	assert.Len(t, slept, 2)

	now = now.Add(61 * time.Second)
	wrongBearer()
	assert.Len(t, slept, 2)
}

func TestSleepEndsWithRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	start := time.Now()
	sleepContext(ctx, time.Minute)
	assert.Less(t, time.Since(start), time.Second)
}

func TestSettingTokenStillWorks(t *testing.T) {
	srv := authServer(t, ServerConfig{Host: "0.0.0.0", AuthToken: "old-token"})
	rec := serve(t, srv, call{method: "GET", target: "/api/status", host: "192.168.1.50:18490", header: bearer("old-token")})
	assert.Equal(t, http.StatusOK, rec.Code)
	rec = serve(t, srv, call{method: "POST", target: "/api/login", body: `{"key":"old-token"}`, host: "192.168.1.50:18490"})
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestDamagedAuthFileStillAllowsSetting(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "auth.json")
	require.NoError(t, os.WriteFile(path, []byte("{oops"), 0o600))
	srv := authServer(t, ServerConfig{ConfigDir: dir, Host: "0.0.0.0", AuthToken: "t"})

	proof, cookie := logIn(t, srv, "t")
	assert.Equal(t, http.StatusOK, serve(t, srv, call{method: "GET", target: "/api/status", header: proof, cookie: cookie}).Code)
	assert.Equal(t, http.StatusOK, serve(t, srv, call{method: "GET", target: "/api/status", header: bearer("t")}).Code)
	assert.Equal(t, http.StatusUnauthorized, serve(t, srv, call{method: "GET", target: "/api/status", header: bearer("other")}).Code)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "{oops", string(data))
}

type versionProvider struct {
	mockUptimeMetricsProvider
	version string
}

func (v *versionProvider) GetDaemonSnapshot(context.Context) (*DaemonSnapshot, error) {
	return &DaemonSnapshot{Version: v.version}, nil
}

func TestName(t *testing.T) {
	ask := func(srv *Server, header map[string]string) nameResponse {
		rec := serve(t, srv, call{method: "GET", target: "/api/name", header: header})
		require.Equal(t, http.StatusOK, rec.Code)
		var got nameResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		return got
	}

	srv := authServer(t, ServerConfig{Name: "box", Version: "0.5.0", Host: "0.0.0.0", UptimeProvider: &versionProvider{version: "0.4.0"}})
	got := ask(srv, bearer(newKey(t, srv, "watch", webauth.Observer)))
	assert.Equal(t, nameResponse{Name: "box", OwnName: true, RunnerVersion: "0.4.0", WebVersion: "0.5.0", Role: webauth.Observer, Unencrypted: true}, got)

	got = ask(authServer(t, ServerConfig{}), nil)
	assert.NotEmpty(t, got.Name)
	assert.False(t, got.OwnName)
	assert.Empty(t, got.RunnerVersion)
	assert.Equal(t, webauth.Admin, got.Role)
	assert.False(t, got.Unencrypted)

	for _, cfg := range []ServerConfig{{PublicURL: "https://a.example"}, {Host: "0.0.0.0", AllowHTTP: true}} {
		cfg.AuthToken = "t"
		assert.False(t, ask(authServer(t, cfg), bearer("t")).Unencrypted)
	}
}
