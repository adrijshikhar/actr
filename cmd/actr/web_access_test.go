package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setTerminal(t *testing.T, terminal bool) {
	t.Helper()
	orig := isTerminalFunc
	t.Cleanup(func() { isTerminalFunc = orig })
	isTerminalFunc = func(uintptr) bool { return terminal }
}

func TestPrintFirstKeyOnlyOnce(t *testing.T) {
	t.Setenv("ACTR_WEB_TOKEN", "")
	store, err := openKeyStore(t.TempDir())
	require.NoError(t, err)

	var out bytes.Buffer
	created, err := printFirstKey(&out, store)
	require.NoError(t, err)
	assert.True(t, created)
	heading := "Access key \"main\" (shown one time, save it now):\n  "
	require.True(t, strings.HasPrefix(out.String(), heading), out.String())
	_, ok := store.CheckKey(strings.TrimSpace(strings.TrimPrefix(out.String(), heading)))
	assert.True(t, ok)

	out.Reset()
	created, err = printFirstKey(&out, store)
	require.NoError(t, err)
	assert.False(t, created)
	assert.Empty(t, out.String())
}

func TestOpenKeyStoreTakesTheConfigTokenFirst(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "web.yaml"), []byte("auth_token: filetoken\n"), 0o600))
	t.Setenv("ACTR_WEB_TOKEN", "envtoken")

	store, err := openKeyStore(dir)
	require.NoError(t, err)
	_, ok := store.CheckKey("filetoken")
	assert.True(t, ok)
	_, ok = store.CheckKey("envtoken")
	assert.False(t, ok)
}

func TestOldTokenSurvivesUpdate(t *testing.T) {
	for _, entry := range restartEnv([]string{}, "oldtoken") {
		name, value, _ := strings.Cut(entry, "=")
		t.Setenv(name, value)
	}
	store, err := openKeyStore(t.TempDir())
	require.NoError(t, err)

	access, ok := store.CheckKey("oldtoken")
	require.True(t, ok)
	assert.Equal(t, webauth.Admin, access.Role)

	var out bytes.Buffer
	created, err := printFirstKey(&out, store)
	require.NoError(t, err)
	assert.False(t, created)
	assert.Empty(t, out.String())
}

func TestStartPrintsNoKeyWithoutTerminal(t *testing.T) {
	for _, remote := range []bool{false, true} {
		for _, managed := range []bool{false, true} {
			for _, terminal := range []bool{false, true} {
				want := remote && !managed && terminal
				assert.Equal(t, want, shouldShowFirstKey(remote, managed, terminal), "remote=%t managed=%t terminal=%t", remote, managed, terminal)
			}
		}
	}
}

func TestShowFirstKeyAtStart(t *testing.T) {
	setTerminal(t, true)
	run := func(opts webStartOptions) (string, string) {
		var out, errOut bytes.Buffer
		cmd := &cobra.Command{}
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		showFirstKey(cmd, opts)
		return out.String(), errOut.String()
	}

	dir := t.TempDir()
	out, _ := run(webStartOptions{host: "127.0.0.1", cfgDir: dir})
	assert.Empty(t, out)
	out, _ = run(webStartOptions{host: "127.0.0.1", publicURL: "https://a.example", cfgDir: dir})
	assert.Contains(t, out, webauth.KeyPrefix)
	out, _ = run(webStartOptions{host: "0.0.0.0", cfgDir: dir})
	assert.Empty(t, out, "a key exists already")

	damaged := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(damaged, "auth.json"), []byte("{oops"), 0o600))
	out, errOut := run(webStartOptions{host: "0.0.0.0", cfgDir: damaged})
	assert.Empty(t, out)
	assert.Contains(t, errOut, "auth.json")
}

func TestWarnUnencrypted(t *testing.T) {
	var out bytes.Buffer
	warnUnencrypted(&out, webStartOptions{host: "127.0.0.1"})
	warnUnencrypted(&out, webStartOptions{host: "0.0.0.0", allowHTTP: true})
	warnUnencrypted(&out, webStartOptions{host: "0.0.0.0", publicURL: "https://a.example"})
	assert.Empty(t, out.String())
	warnUnencrypted(&out, webStartOptions{host: "0.0.0.0"})
	assert.Equal(t, unencryptedWarning+"\n", out.String())
}

func TestWebCmd_RefusesPublicURLWithoutHTTPS(t *testing.T) {
	for _, address := range []string{"http://a.example", "https://a.example/path"} {
		cmd := newWebCmd()
		cmd.SetOut(new(bytes.Buffer))
		cmd.SetErr(new(bytes.Buffer))
		cmd.SetArgs([]string{"--foreground", "--port", "0", "--no-open", "--config-dir", t.TempDir(), "--public-url", address})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		err := cmd.ExecuteContext(ctx)
		cancel()
		require.ErrorContains(t, err, "public", address)
	}
}
