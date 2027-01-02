package web

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestKeysRoutes(t *testing.T) {
	srv := authServer(t, ServerConfig{})
	boss := newKey(t, srv, "boss", webauth.Admin)
	do := func(method, target, body string) (int, map[string]any, string) {
		t.Helper()
		rec := serve(t, srv, call{method: method, target: target, body: body, header: bearer(boss)})
		var got map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got), rec.Body.String())
		return rec.Code, got, rec.Body.String()
	}
	refused := func(method, target, body string, status int, code string) {
		t.Helper()
		got, resp, _ := do(method, target, body)
		assert.Equal(t, status, got, target+body)
		if code != "" {
			assert.Equal(t, code, resp["code"], target+body)
		}
	}

	status, created, _ := do("POST", "/api/keys", `{"name":"laptop","role":"observer","expires_days":90}`)
	require.Equal(t, http.StatusOK, status)
	key, _ := created["key"].(string)
	assert.True(t, strings.HasPrefix(key, webauth.KeyPrefix))
	assert.Equal(t, "laptop", created["name"])
	assert.Equal(t, "observer", created["role"])

	status, list, raw := do("GET", "/api/keys", "")
	require.Equal(t, http.StatusOK, status)
	assert.NotContains(t, raw, webauth.KeyPrefix)
	keys, _ := list["keys"].([]any)
	require.Len(t, keys, 2)
	byName := map[string]map[string]any{}
	for _, k := range keys {
		m := k.(map[string]any)
		byName[m["name"].(string)] = m
	}
	assert.Equal(t, true, byName["boss"]["current"])
	assert.Equal(t, false, byName["laptop"]["current"])
	assert.Nil(t, byName["boss"]["expires"])
	assert.Nil(t, byName["laptop"]["last_used"])
	assert.Contains(t, byName["laptop"], "last_used")
	expires, err := time.Parse(time.RFC3339, byName["laptop"]["expires"].(string))
	require.NoError(t, err)
	assert.WithinDuration(t, time.Now().Add(90*24*time.Hour), expires, time.Minute)

	status, rotated, _ := do("POST", "/api/keys/laptop/rotate", "")
	require.Equal(t, http.StatusOK, status)
	assert.Equal(t, "observer", rotated["role"])
	assert.NotEqual(t, key, rotated["key"])
	assert.True(t, strings.HasPrefix(rotated["key"].(string), webauth.KeyPrefix))

	refused("POST", "/api/keys", `{"name":"laptop","role":"admin"}`, 409, "name_taken")
	refused("POST", "/api/keys", `{"name":"No Such","role":"admin"}`, 400, "bad_name")
	refused("POST", "/api/keys", `{"name":"x","role":"root"}`, 400, "bad_role")
	refused("POST", "/api/keys", `{"name":"x","role":"admin","expires_days":-1}`, 400, "")
	refused("POST", "/api/keys", `{"name":"x","role":"admin","expires_days":999999999}`, 400, "")
	refused("POST", "/api/keys", `{`, 400, "")
	refused("DELETE", "/api/keys/boss", "", 409, "current_key")
	refused("DELETE", "/api/keys/nope", "", 404, "no_such_key")
	refused("POST", "/api/keys/nope/rotate", "", 404, "no_such_key")

	status, gone, _ := do("DELETE", "/api/keys/laptop", "")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, map[string]any{"name": "laptop"}, gone)
}

func TestKeyRotate_SaysWhetherTheKeyIsInUse(t *testing.T) {
	srv := authServer(t, ServerConfig{})
	boss := newKey(t, srv, "boss", webauth.Admin)
	newKey(t, srv, "spare", webauth.Admin)
	for _, tc := range []struct{ name, want string }{{"spare", `"current":false`}, {"boss", `"current":true`}} {
		rec := serve(t, srv, call{method: "POST", target: "/api/keys/" + tc.name + "/rotate", header: bearer(boss)})
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), tc.want, tc.name)
	}
}
