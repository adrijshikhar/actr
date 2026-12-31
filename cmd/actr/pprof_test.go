package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStartPprofServer_ServesAndStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	addr, stop, err := startPprofServer(ctx, "127.0.0.1:0")
	require.NoError(t, err)
	defer stop()

	client := &http.Client{Timeout: 2 * time.Second}
	resp, err := client.Get("http://" + addr + "/debug/pprof/")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	cancel()
	time.Sleep(50 * time.Millisecond)
	resp, err = client.Get("http://" + addr + "/debug/pprof/")
	if resp != nil {
		_ = resp.Body.Close()
	}
	assert.Error(t, err)
}

func TestResolveWebAuthToken(t *testing.T) {
	tok, gen, err := resolveWebAuthToken("127.0.0.1", "")
	require.NoError(t, err)
	assert.False(t, gen)
	assert.Empty(t, tok)

	tok, gen, err = resolveWebAuthToken("0.0.0.0", "")
	require.NoError(t, err)
	assert.True(t, gen)
	assert.Len(t, tok, 64)

	tok, gen, err = resolveWebAuthToken("0.0.0.0", "custom-token")
	require.NoError(t, err)
	assert.False(t, gen)
	assert.Equal(t, "custom-token", tok)
}
