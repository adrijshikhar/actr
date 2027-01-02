package web

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalSessionEndsWhenServerGoesHeadless(t *testing.T) {
	dir := t.TempDir()
	local := authServer(t, ServerConfig{ConfigDir: dir})
	remote := authServer(t, ServerConfig{ConfigDir: dir, PublicURL: "https://a.example"})
	newCode := func() string {
		code, err := webauth.Open(dir).NewLocalCode()
		require.NoError(t, err)
		return `{"code":"` + code + `"}`
	}

	rec := serve(t, local, call{method: "POST", target: "/api/login", body: newCode()})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct{ Proof string }
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	status := call{method: "GET", target: "/api/status", header: map[string]string{"X-Actr-Session": body.Proof}, cookie: rec.Result().Cookies()[0]}

	assert.Equal(t, http.StatusOK, serve(t, local, status).Code)
	assert.Equal(t, http.StatusUnauthorized, serve(t, remote, status).Code)
	assert.Equal(t, http.StatusUnauthorized, serve(t, remote, call{method: "POST", target: "/api/login", body: newCode()}).Code)
}

func TestSentKeyDecidesWithoutLogin(t *testing.T) {
	srv := authServer(t, ServerConfig{})
	observer := bearer(newKey(t, srv, "watch", webauth.Observer))
	role := func(header map[string]string) string {
		rec := serve(t, srv, call{method: "GET", target: "/api/name", header: header})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var body nameResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		return string(body.Role)
	}
	assert.Equal(t, "admin", role(nil))
	assert.Equal(t, "observer", role(observer))

	rec := serve(t, srv, call{method: "POST", target: "/api/service/stop", header: observer})
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), `"role"`)

	for _, target := range []string{"/api/name", "/api/status", "/api/keys", "/servers/x/api/status"} {
		rec = serve(t, srv, call{method: "GET", target: target, header: bearer("wrong-key")})
		assert.Equal(t, http.StatusUnauthorized, rec.Code, target)
		assert.Contains(t, rec.Body.String(), `"wrong_key"`, target)
	}
}
