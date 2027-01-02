package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type webInstallFake struct {
	dir           string
	calls         []string
	webStatus     string
	webInstallErr error
	lingerOff     bool
}

// newWebInstallFake replaces everything that reaches a real service, for the daemon and the web service.
func newWebInstallFake(t *testing.T) *webInstallFake {
	t.Helper()
	for _, env := range []string{"ACTR_WEB_HOST", "ACTR_WEB_PORT", "ACTR_WEB_TOKEN", "ACTR_WEB_SECURE_COOKIE", "ACTR_WEB_NO_OPEN"} {
		t.Setenv(env, "")
	}
	f := &webInstallFake{dir: t.TempDir(), webStatus: "not installed"}

	origInstall, origStart, origStatus := serviceInstallFunc, serviceStartFunc, serviceStatusFunc
	origStop, origUninstall := serviceStopFunc, serviceUninstallFunc
	origWebInstall, origWebStart, origWebStatus := webInstallFunc, webStartFunc, webStatusFunc
	origWebStop, origWebUninstall := webStopFunc, webUninstallFunc
	origLinger, origAddresses, origTerminal := lingerFunc, addressesFunc, isTerminalFunc
	origOS := hostOS
	t.Cleanup(func() {
		serviceInstallFunc, serviceStartFunc, serviceStatusFunc = origInstall, origStart, origStatus
		serviceStopFunc, serviceUninstallFunc = origStop, origUninstall
		webInstallFunc, webStartFunc, webStatusFunc = origWebInstall, origWebStart, origWebStatus
		webStopFunc, webUninstallFunc = origWebStop, origWebUninstall
		lingerFunc, addressesFunc, isTerminalFunc = origLinger, origAddresses, origTerminal
		hostOS = origOS
	})

	record := func(name string) error {
		f.calls = append(f.calls, name)
		return nil
	}
	serviceInstallFunc = func(string, ...string) error { return record("install") }
	serviceStartFunc = func() error { return record("start") }
	serviceStatusFunc = func() (string, error) { return "running", record("status") }
	serviceStopFunc = func() error { return record("stop") }
	serviceUninstallFunc = func() error { return record("uninstall") }
	webInstallFunc = func(string, string, bool) error {
		_ = record("web install")
		return f.webInstallErr
	}
	webStartFunc = func() error { return record("web start") }
	webStatusFunc = func() (string, error) { return f.webStatus, nil }
	webStopFunc = func() error { return record("web stop") }
	webUninstallFunc = func() error { return record("web uninstall") }
	lingerFunc = func(context.Context) (string, bool, error) { return "someone", !f.lingerOff, nil }
	addressesFunc = func() []string { return []string{"192.168.1.20"} }
	hostOS = "linux"
	isTerminalFunc = func(uintptr) bool { return false }
	return f
}

func (f *webInstallFake) run(args ...string) (string, error) {
	cmd := newWebCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(append([]string{"install", "--config-dir", f.dir}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func (f *webInstallFake) webConfig(t *testing.T) config.WebYAMLConfig {
	t.Helper()
	cfg, err := config.LoadWebYAMLConfig(f.dir)
	require.NoError(t, err)
	return cfg
}

func (f *webInstallFake) assertNothingWritten(t *testing.T) {
	t.Helper()
	assert.NoFileExists(t, filepath.Join(f.dir, config.WebConfigFile))
	assert.NoFileExists(t, filepath.Join(f.dir, "auth.json"))
	assert.Empty(t, f.calls)
}

// flag is how printed commands name the config folder of the test.
func (f *webInstallFake) flag() string { return " --config-dir '" + f.dir + "'" }

func TestWebInstallLocalMakesNoKey(t *testing.T) {
	for _, args := range [][]string{nil, {"--name", "box"}} {
		f := newWebInstallFake(t)
		out, err := f.run(args...)
		require.NoError(t, err, out)
		assert.Equal(t, "Web service installed successfully\nStart it:   actr web start\nBrowser:    open http://127.0.0.1:18490\n", out)
		assert.Equal(t, []string{"web install"}, f.calls)
		assert.NoFileExists(t, filepath.Join(f.dir, "auth.json"))
		if args != nil {
			assert.Equal(t, "box", f.webConfig(t).Name)
		}
	}
}

func TestWebInstallNetworkHostWarnsAboutPlainHTTP(t *testing.T) {
	f := newWebInstallFake(t)
	out, err := f.run("--host", "192.168.1.20")
	require.NoError(t, err, out)
	assert.Regexp(t, `(?s)^Web service installed successfully\nAccess key "main" .*\nStart it: .*\n`+
		`Browser:    open http://192\.168\.1\.20:18490 and enter the access key\nMore keys: .*\nNot encrypted: others in this network can read the access key\. `, out)

	require.NoError(t, config.SaveWebConfig(f.dir, config.WebYAMLConfig{Host: "192.168.1.20", AllowHTTP: true}))
	out, err = f.run()
	require.NoError(t, err, out)
	assert.NotContains(t, out, "Not encrypted")
	assert.True(t, f.webConfig(t).AllowHTTP)
}

func TestWebInstallHostAndPublicURLResetEachOther(t *testing.T) {
	f := newWebInstallFake(t)
	require.NoError(t, config.SaveWebConfig(f.dir, config.WebYAMLConfig{Host: "192.168.1.20"}))
	run := func(args ...string) config.WebYAMLConfig {
		out, err := f.run(args...)
		require.NoError(t, err, out)
		return f.webConfig(t)
	}

	cfg := run("--public-url", "https://a.example")
	assert.Equal(t, "127.0.0.1", cfg.Host)
	run("--host", "0.0.0.0", "--public-url", "https://a.example")
	cfg = run()
	assert.Equal(t, "0.0.0.0", cfg.Host)
	assert.Equal(t, "https://a.example", cfg.PublicURL)
	cfg = run("--host", "192.168.1.20")
	assert.Empty(t, cfg.PublicURL)
}

func TestRunnerInstallHasNoWebFlags(t *testing.T) {
	f := newWebInstallFake(t)
	cmd := newRunnerCmd()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"install", "--config-dir", f.dir, "--headless"})
	require.ErrorContains(t, cmd.Execute(), "unknown flag: --headless")
	f.assertNothingWritten(t)
}

func TestWebInstallPublicURL(t *testing.T) {
	f := newWebInstallFake(t)
	out, err := f.run("--public-url", "https://a.example")
	require.NoError(t, err, out)
	cfg := f.webConfig(t)
	assert.Equal(t, "127.0.0.1", cfg.Host)
	assert.Equal(t, "https://a.example", cfg.PublicURL)
	require.NotNil(t, cfg.Port)
	assert.Equal(t, 18490, *cfg.Port)
	assert.Equal(t, []string{"web install"}, f.calls)
	assert.Regexp(t, `(?s)^Web service installed successfully\n`+
		`Access key "main" \(shown one time, save it now\):\n  actr_key_[a-z2-7]{52}\n`+
		`Start it:   actr web start\nBrowser:    open https://a\.example and enter the access key\nMore keys:  actr keys create <name>`+regexp.QuoteMeta(f.flag())+`\n`, out)
}

func TestWebInstallPrintsFirstAddressForWildcardHost(t *testing.T) {
	f := newWebInstallFake(t)
	out, err := f.run("--host", "0.0.0.0", "--port", "19500")
	require.NoError(t, err, out)
	assert.Contains(t, out, "open http://192.168.1.20:19500 and")
	assert.Equal(t, []string{"web install"}, f.calls, "the runner is never touched")
}

func TestWebInstallAgainKeepsKeys(t *testing.T) {
	f := newWebInstallFake(t)
	out, err := f.run("--host", "192.168.1.20", "--name", "box", "--port", "19500")
	require.NoError(t, err, out)
	store, err := openKeyStore(f.dir)
	require.NoError(t, err)
	keys, err := store.Keys()
	require.NoError(t, err)

	f.calls, f.webStatus = nil, "running"
	out, err = f.run()
	require.NoError(t, err, out)
	assert.Equal(t, []string{"web install"}, f.calls)
	assert.Contains(t, out, "Access keys stay as they are.")
	assert.Contains(t, out, "\nRestart it to use the new settings: actr web stop && actr web start\n")
	assert.NotContains(t, out, "Start it:")
	assert.NotContains(t, out, "actr_key_")
	after, err := store.Keys()
	require.NoError(t, err)
	assert.Equal(t, keys, after)
	cfg := f.webConfig(t)
	assert.Equal(t, "box", cfg.Name)
	assert.Equal(t, "192.168.1.20", cfg.Host)
	require.NotNil(t, cfg.Port)
	assert.Equal(t, 19500, *cfg.Port)
}

func TestWebInstallIgnoresTokenOfTheShell(t *testing.T) {
	f := newWebInstallFake(t)
	t.Setenv("ACTR_WEB_TOKEN", "x")
	out, err := f.run("--public-url", "https://a.example")
	require.NoError(t, err, out)
	assert.Contains(t, out, "actr_key_")
}

func TestWebInstallKeepsPortOfOldService(t *testing.T) {
	f := newWebInstallFake(t)
	require.NoError(t, writeWebPIDInfo(f.dir, webPIDInfo{PID: os.Getpid(), Port: 19000, Managed: true}))
	out, err := f.run("--public-url", "https://a.example")
	require.NoError(t, err, out)
	cfg := f.webConfig(t)
	require.NotNil(t, cfg.Port)
	assert.Equal(t, 19000, *cfg.Port)
}

func TestWebInstallFromHTTPSToPrivateNetwork(t *testing.T) {
	f := newWebInstallFake(t)
	out, err := f.run("--public-url", "https://a.example")
	require.NoError(t, err, out)
	out, err = f.run("--host", "192.168.1.20")
	require.NoError(t, err, out)
	assert.Empty(t, f.webConfig(t).PublicURL)
	assert.Contains(t, out, "open http://192.168.1.20:18490 and")

	out, err = f.run("--public-url", "https://a.example")
	require.NoError(t, err, out)
	out, err = f.run("--public-url", "")
	require.NoError(t, err, out)
	assert.Empty(t, f.webConfig(t).PublicURL)
	assert.Equal(t, "127.0.0.1", f.webConfig(t).Host)
}

func TestWebInstallLingerOffOnlyHints(t *testing.T) {
	f := newWebInstallFake(t)
	f.lingerOff = true
	out, err := f.run("--public-url", "https://a.example")
	require.NoError(t, err, out)
	assert.Contains(t, out, "It stops when you log out. To keep it running: sudo loginctl enable-linger someone\n")
	assert.Equal(t, []string{"web install"}, f.calls)

	lingerFunc = func(context.Context) (string, bool, error) { return "someone", false, errors.New("no bus") }
	out, err = f.run()
	require.NoError(t, err, out)
	assert.NotContains(t, out, "no bus")
	assert.NotContains(t, out, "enable-linger")
}

func TestWebInstallPlainHTTPTurnsSecureCookieOff(t *testing.T) {
	f := newWebInstallFake(t)
	on := true
	require.NoError(t, config.SaveWebConfig(f.dir, config.WebYAMLConfig{PublicURL: "https://a.example", SecureCookie: &on}))
	out, err := f.run()
	require.NoError(t, err, out)
	assert.True(t, *f.webConfig(t).SecureCookie, "kept while HTTPS stays")
	out, err = f.run("--host", "192.168.1.20")
	require.NoError(t, err, out)
	require.NotNil(t, f.webConfig(t).SecureCookie)
	assert.False(t, *f.webConfig(t).SecureCookie)
}

func TestWebInstallPutsWebConfigBackWhenInstallFails(t *testing.T) {
	f := newWebInstallFake(t)
	f.webInstallErr = errors.New("boom")
	_, err := f.run("--public-url", "https://a.example")
	require.ErrorContains(t, err, "boom")
	assert.NoFileExists(t, filepath.Join(f.dir, config.WebConfigFile))

	path := filepath.Join(f.dir, config.WebConfigFile)
	old := []byte("# mine\nname: box\n")
	require.NoError(t, os.WriteFile(path, old, 0o600))
	_, err = f.run("--public-url", "https://a.example")
	require.ErrorContains(t, err, "boom")
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, old, got)
}

func TestWebInstallOSNotes(t *testing.T) {
	f := newWebInstallFake(t)
	hostOS = "darwin"
	out, err := f.run("--public-url", "https://a.example")
	require.NoError(t, err, out)
	assert.Contains(t, out, "It runs only while you are logged in.\n")
	hostOS = "linux"
	out, err = f.run()
	require.NoError(t, err, out)
	assert.NotContains(t, out, "only while you are logged in")
	hostOS = "android"
	out, err = f.run()
	require.NoError(t, err, out)
	assert.Contains(t, out, "Termux:Boot")
}

func TestWebInstallIgnoresBlankToken(t *testing.T) {
	f := newWebInstallFake(t)
	require.NoError(t, config.SaveWebConfig(f.dir, config.WebYAMLConfig{AuthToken: "  "}))
	out, err := f.run("--public-url", "https://a.example")
	require.NoError(t, err, out)
	assert.Contains(t, out, "actr_key_")
}

func TestWebInstallPrintsKeyWhenInstallFails(t *testing.T) {
	f := newWebInstallFake(t)
	f.webInstallErr = errors.New("boom")
	out, err := f.run("--public-url", "https://a.example")
	require.ErrorContains(t, err, "boom")
	assert.Contains(t, out, "actr_key_")
	assert.NotContains(t, out, "installed successfully")
}

func TestWebInstallStatusErrorCountsAsNotRunning(t *testing.T) {
	f := newWebInstallFake(t)
	webStatusFunc = func() (string, error) { return "", errors.New("no bus") }
	out, err := f.run()
	require.NoError(t, err, out)
	assert.Contains(t, out, "Start it:   actr web start\n")
}
