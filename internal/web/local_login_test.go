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
	local := authServer(t, ServerConfig{ConfigDir: dir, AuthToken: "t"})
	remote := authServer(t, ServerConfig{ConfigDir: dir, AuthToken: "t", PublicURL: "https://a.example"})
	newCode := func() string {
		code, err := webauth.Open(dir, "").NewLocalCode()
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
