package main

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBrowserURL(t *testing.T) {
	const server = "http://127.0.0.1:1234"
	dir := t.TempDir()

	got := browserURL(dir, server, false)
	code, found := strings.CutPrefix(got, server+"/#login=")
	require.True(t, found, got)
	_, ok, err := webauth.Open(dir, "").UseCode(code)
	require.NoError(t, err)
	assert.True(t, ok)

	assert.Equal(t, server, browserURL(dir, server, true))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "auth.json"), []byte("{"), 0o600))
	assert.Equal(t, server, browserURL(dir, server, false))
}

func TestWebCmd_OpensWithCodeWhenRunning(t *testing.T) {
	for _, name := range []string{"ACTR_WEB_NO_OPEN", "ACTR_WEB_HOST", "ACTR_WEB_TOKEN"} {
		t.Setenv(name, "")
	}
	ts := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer ts.Close()
	_, portStr, err := net.SplitHostPort(ts.Listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)
	dir := t.TempDir()
	require.NoError(t, writeWebPID(dir, os.Getpid(), port))

	var opened string
	orig := openBrowserFunc
	openBrowserFunc = func(url string) error { opened = url; return nil }
	defer func() { openBrowserFunc = orig }()

	cmd := newWebCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--config-dir", dir})
	require.NoError(t, cmd.Execute())

	assert.Contains(t, opened, "/#login=")
	assert.NotContains(t, out.String(), "login=")
}
