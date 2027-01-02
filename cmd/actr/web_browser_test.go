package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	_, ok, err := webauth.Open(dir).UseCode(code)
	require.NoError(t, err)
	assert.True(t, ok)

	assert.Equal(t, server, browserURL(dir, server, true))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "auth.json"), []byte("{"), 0o600))
	assert.Equal(t, server, browserURL(dir, server, false))
}

func TestWebOpensTheRunningDashboard(t *testing.T) {
	origBrowser, origHeadless := openBrowserFunc, isHeadlessFunc
	t.Cleanup(func() { openBrowserFunc, isHeadlessFunc = origBrowser, origHeadless })
	var opened []string
	openBrowserFunc = func(url string) error { opened = append(opened, url); return nil }
	isHeadlessFunc = func() bool { return false }

	dir := t.TempDir()
	base, stop := startTestWeb(t, "--no-open", "--config-dir", dir)
	defer stop()
	run := func(args ...string) (string, error) {
		var out bytes.Buffer
		cmd := newWebCmd()
		cmd.SetOut(&out)
		cmd.SetErr(&out)
		cmd.SetArgs(append([]string{"--config-dir", dir}, args...))
		err := cmd.Execute()
		return out.String(), err
	}
	printed := "The dashboard already runs at " + base + "\n"

	require.EventuallyWithT(t, func(c *assert.CollectT) {
		_, ok := readWebAddress(filepath.Join(dir, "web.lock"))
		assert.True(c, ok)
	}, 5*time.Second, 10*time.Millisecond)
	out, err := run()
	require.NoError(t, err)
	assert.Equal(t, printed, out)
	require.Len(t, opened, 1)
	code, found := strings.CutPrefix(opened[0], base+"/#login=")
	require.True(t, found, opened[0])
	_, ok, err := webauth.Open(dir).UseCode(code)
	require.NoError(t, err)
	assert.True(t, ok)

	for _, args := range [][]string{{"--no-open"}, {"--managed"}, nil} {
		isHeadlessFunc = func() bool { return args == nil }
		out, err := run(args...)
		require.NoError(t, err, args)
		assert.Equal(t, printed, out, args)
	}
	for _, args := range [][]string{{"--port", "19321"}, {"--host", "127.0.0.1"}, {"--public-url", "https://a.example"}, {"--demo"}} {
		_, err := run(args...)
		assert.ErrorContains(t, err, "a dashboard already runs for", args)
	}
	assert.Len(t, opened, 1)
}

// A public address opens as it is: the server refuses local codes then.
func TestWebOpensThePublicAddressOfTheRunningDashboard(t *testing.T) {
	origBrowser, origHeadless := openBrowserFunc, isHeadlessFunc
	t.Cleanup(func() { openBrowserFunc, isHeadlessFunc = origBrowser, origHeadless })
	var opened string
	openBrowserFunc = func(url string) error { opened = url; return nil }
	isHeadlessFunc = func() bool { return false }

	dir := t.TempDir()
	lock, err := acquireFileLock(filepath.Join(dir, "web.lock"))
	require.NoError(t, err)
	defer func() { _ = lock.Release() }()
	cmd := newWebCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs([]string{"--config-dir", dir})
	require.ErrorContains(t, cmd.Execute(), "a dashboard already runs for", "no address yet")

	require.NoError(t, lock.writeWebAddress(webAddress{URL: "http://127.0.0.1:1234", PublicURL: "https://a.example", Remote: true}))
	require.NoError(t, cmd.Execute())
	assert.Equal(t, "https://a.example", opened)
	assert.Contains(t, out.String(), "The dashboard already runs at https://a.example\n")
}
