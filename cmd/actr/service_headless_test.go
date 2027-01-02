package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type headlessFake struct {
	dir           string
	calls         []string
	runnerStatus  string
	webStatus     string
	webInstallErr error
	lingerOff     bool
	runnerDir     string
}

// newHeadlessFake replaces everything that reaches a real service, for the daemon and the web service.
func newHeadlessFake(t *testing.T) *headlessFake {
	t.Helper()
	f := &headlessFake{dir: t.TempDir(), runnerStatus: "not installed", webStatus: "not installed"}

	origInstall, origStart, origStatus := serviceInstallFunc, serviceStartFunc, serviceStatusFunc
	origStop, origUninstall := serviceStopFunc, serviceUninstallFunc
	origWebInstall, origWebStart, origWebStatus := webInstallFunc, webStartFunc, webStatusFunc
	origWebStop, origWebUninstall := webStopFunc, webUninstallFunc
	origLinger, origAddresses, origHealth, origTerminal := lingerFunc, addressesFunc, healthWaitFunc, isTerminalFunc
	origRunnerDir, origOS := serviceConfigDirFunc, headlessOS
	t.Cleanup(func() {
		serviceInstallFunc, serviceStartFunc, serviceStatusFunc = origInstall, origStart, origStatus
		serviceStopFunc, serviceUninstallFunc = origStop, origUninstall
		webInstallFunc, webStartFunc, webStatusFunc = origWebInstall, origWebStart, origWebStatus
		webStopFunc, webUninstallFunc = origWebStop, origWebUninstall
		lingerFunc, addressesFunc, healthWaitFunc, isTerminalFunc = origLinger, origAddresses, origHealth, origTerminal
		serviceConfigDirFunc, headlessOS = origRunnerDir, origOS
	})

	record := func(name string) error {
		f.calls = append(f.calls, name)
		return nil
	}
	serviceInstallFunc = func(string, ...string) error { return record("install") }
	serviceStartFunc = func() error { return record("start") }
	serviceStatusFunc = func() (string, error) { return f.runnerStatus, nil }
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
	healthWaitFunc = func(context.Context, string, string, int) error { return nil }
	serviceConfigDirFunc = func() string { return f.runnerDir }
	headlessOS = "linux"
	isTerminalFunc = func(uintptr) bool { return false }
	return f
}

func (f *headlessFake) run(args ...string) (string, error) {
	cmd := newServiceCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(append([]string{"install", "--config-dir", f.dir}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func (f *headlessFake) webConfig(t *testing.T) config.WebYAMLConfig {
	t.Helper()
	cfg, err := config.LoadWebYAMLConfig(f.dir)
	require.NoError(t, err)
	return cfg
}

func (f *headlessFake) assertNothingWritten(t *testing.T) {
	t.Helper()
	assert.NoFileExists(t, filepath.Join(f.dir, config.WebConfigFile))
	assert.NoFileExists(t, filepath.Join(f.dir, "auth.json"))
	assert.Empty(t, f.calls)
}

// flag is how printed commands name the config folder of the test.
func (f *headlessFake) flag() string { return " --config-dir '" + f.dir + "'" }

func TestHeadlessNeedsSafeWay(t *testing.T) {
	for _, args := range [][]string{
		{"--headless", "--host", "192.168.1.20"},
		{"--headless"},
		{"--headless", "--allow-http"},
	} {
		f := newHeadlessFake(t)
		out, err := f.run(args...)
		require.Error(t, err, args)
		assert.Contains(t, out, "actr service install --headless --host 192.168.1.20 --allow-http"+f.flag()+"\n")
		assert.Contains(t, out, "actr service install --headless --public-url https://<your-domain>"+f.flag()+"\n")
		f.assertNothingWritten(t)
	}

	f := newHeadlessFake(t)
	addressesFunc = func() []string { return nil }
	out, err := f.run("--headless", "--name", "box")
	require.Error(t, err)
	assert.Contains(t, out, "--host <address of this computer> --allow-http --name box"+f.flag()+"\n")
}

func TestHeadlessOptionsNeedFlag(t *testing.T) {
	for _, args := range [][]string{
		{"--name", "box"}, {"--host", "0.0.0.0"}, {"--port", "1"}, {"--public-url", "https://a.example"}, {"--allow-http"},
	} {
		f := newHeadlessFake(t)
		_, err := f.run(args...)
		require.ErrorContains(t, err, "need --headless", args)
		f.assertNothingWritten(t)
	}
}

func TestHeadlessPublicURL(t *testing.T) {
	f := newHeadlessFake(t)
	require.NoError(t, os.WriteFile(filepath.Join(f.dir, ".runner"), []byte("{}"), 0o600))
	out, err := f.run("--headless", "--public-url", "https://a.example")
	require.NoError(t, err, out)
	cfg := f.webConfig(t)
	assert.Equal(t, "127.0.0.1", cfg.Host)
	assert.Equal(t, "https://a.example", cfg.PublicURL)
	require.NotNil(t, cfg.Port)
	assert.Equal(t, 18490, *cfg.Port)
	assert.Equal(t, []string{"install", "start", "web install", "web start"}, f.calls)
	assert.Regexp(t, `(?s)^Runner service installed and started\.\nServer running at https://a\.example\n`+
		`Access key "main" \(shown one time, save it now\):\n  actr_key_[a-z2-7]{52}\n`+
		`Browser:    open the address and enter the access key\nMore keys:  actr keys create <name>`+regexp.QuoteMeta(f.flag())+`\n`, out)
}

func TestHeadlessPrintsFirstAddressForWildcardHost(t *testing.T) {
	f := newHeadlessFake(t)
	out, err := f.run("--headless", "--host", "0.0.0.0", "--allow-http", "--port", "19500")
	require.NoError(t, err, out)
	assert.Contains(t, out, "Register the runner: actr register"+f.flag()+"\n")
	assert.Contains(t, out, "Server running at http://192.168.1.20:19500\n")
	assert.False(t, slices.Contains(f.calls, "start"), "an unregistered runner is not started")
}

func TestHeadlessAgainWhileJobsRun(t *testing.T) {
	f := newHeadlessFake(t)
	require.NoError(t, os.WriteFile(filepath.Join(f.dir, ".runner"), []byte("{}"), 0o600))
	out, err := f.run("--headless", "--host", "192.168.1.20", "--allow-http", "--name", "box", "--port", "19500")
	require.NoError(t, err, out)
	store, err := openKeyStore(f.dir)
	require.NoError(t, err)
	keys, err := store.Keys()
	require.NoError(t, err)

	for _, status := range []string{"running", "starting"} {
		f.calls, f.runnerStatus, f.webStatus = nil, status, "running"
		out, err = f.run("--headless")
		require.NoError(t, err, out)
		assert.Equal(t, []string{"web install", "web stop", "web start"}, f.calls, status)
		assert.Contains(t, out, "Runner service was running already and was left as it is.\n")
		assert.Contains(t, out, "Access keys stay as they are.")
		assert.NotContains(t, out, "actr_key_")
	}
	after, err := store.Keys()
	require.NoError(t, err)
	assert.Equal(t, keys, after)
	cfg := f.webConfig(t)
	assert.Equal(t, "box", cfg.Name)
	assert.Equal(t, "192.168.1.20", cfg.Host)
	assert.True(t, cfg.AllowHTTP)
	require.NotNil(t, cfg.Port)
	assert.Equal(t, 19500, *cfg.Port)
}

func TestHeadlessIgnoresTokenOfTheShell(t *testing.T) {
	f := newHeadlessFake(t)
	t.Setenv("ACTR_WEB_TOKEN", "x")
	out, err := f.run("--headless", "--public-url", "https://a.example")
	require.NoError(t, err, out)
	assert.Contains(t, out, "actr_key_")
}

func TestHeadlessKeepsPortOfOldService(t *testing.T) {
	f := newHeadlessFake(t)
	require.NoError(t, writeWebPIDInfo(f.dir, webPIDInfo{PID: os.Getpid(), Port: 19000, Managed: true}))
	out, err := f.run("--headless", "--public-url", "https://a.example")
	require.NoError(t, err, out)
	cfg := f.webConfig(t)
	require.NotNil(t, cfg.Port)
	assert.Equal(t, 19000, *cfg.Port)
}

func TestHeadlessFromHTTPSToPrivateNetwork(t *testing.T) {
	f := newHeadlessFake(t)
	out, err := f.run("--headless", "--public-url", "https://a.example")
	require.NoError(t, err, out)
	out, err = f.run("--headless", "--host", "192.168.1.20", "--allow-http")
	require.NoError(t, err, out)
	assert.Empty(t, f.webConfig(t).PublicURL)
	assert.Contains(t, out, "Server running at http://192.168.1.20:18490\n")

	out, err = f.run("--headless", "--public-url", "https://a.example")
	require.NoError(t, err, out)
	out, err = f.run("--headless", "--public-url", "", "--host", "192.168.1.20")
	require.NoError(t, err, out)
	assert.Empty(t, f.webConfig(t).PublicURL)
}

func TestHeadlessStopsOnLinger(t *testing.T) {
	f := newHeadlessFake(t)
	f.lingerOff = true
	_, err := f.run("--headless", "--public-url", "https://a.example")
	require.ErrorContains(t, err, `sudo loginctl enable-linger someone`)
	f.assertNothingWritten(t)

	lingerFunc = func(context.Context) (string, bool, error) { return "someone", false, errors.New("no bus") }
	out, err := f.run("--headless", "--public-url", "https://a.example")
	require.NoError(t, err, out)
	assert.Contains(t, out, "no bus")
}

func TestHeadlessStopsOnForeignDashboard(t *testing.T) {
	f := newHeadlessFake(t)
	require.NoError(t, writeWebPIDInfo(f.dir, webPIDInfo{PID: os.Getpid(), Port: 19000}))
	_, err := f.run("--headless", "--public-url", "https://a.example")
	require.ErrorContains(t, err, `Run "actr web stop`+f.flag()+`" first.`)
	f.assertNothingWritten(t)
}

func TestHeadlessPrintsKeyWhenWebFails(t *testing.T) {
	f := newHeadlessFake(t)
	f.webInstallErr = errors.New("boom")
	out, err := f.run("--headless", "--public-url", "https://a.example")
	require.ErrorContains(t, err, "boom")
	assert.Contains(t, out, "actr_key_")

	f = newHeadlessFake(t)
	healthWaitFunc = func(context.Context, string, string, int) error { return errors.New("no answer") }
	out, err = f.run("--headless", "--public-url", "https://a.example")
	require.ErrorContains(t, err, "no answer")
	assert.Contains(t, out, "actr_key_")
}

func TestHeadlessPlainHTTPTurnsSecureCookieOff(t *testing.T) {
	f := newHeadlessFake(t)
	on := true
	require.NoError(t, config.SaveWebConfig(f.dir, config.WebYAMLConfig{PublicURL: "https://a.example", SecureCookie: &on}))
	out, err := f.run("--headless")
	require.NoError(t, err, out)
	assert.True(t, *f.webConfig(t).SecureCookie, "kept while HTTPS stays")
	out, err = f.run("--headless", "--host", "192.168.1.20", "--allow-http")
	require.NoError(t, err, out)
	require.NotNil(t, f.webConfig(t).SecureCookie)
	assert.False(t, *f.webConfig(t).SecureCookie)
}

func TestHeadlessRefusesRunnerOfOtherFolder(t *testing.T) {
	f := newHeadlessFake(t)
	f.runnerStatus, f.runnerDir = "running", t.TempDir()
	_, err := f.run("--headless", "--public-url", "https://a.example")
	require.ErrorContains(t, err, f.runnerDir)
	require.ErrorContains(t, err, f.dir)
	f.assertNothingWritten(t)

	for _, same := range []string{"", f.dir, f.dir + string(filepath.Separator)} {
		f.runnerDir = same
		out, err := f.run("--headless", "--public-url", "https://a.example")
		require.NoError(t, err, out)
	}
}

func TestHeadlessTermuxInstallsOnlyARegisteredRunner(t *testing.T) {
	f := newHeadlessFake(t)
	headlessOS = "android"
	out, err := f.run("--headless", "--public-url", "https://a.example")
	require.NoError(t, err, out)
	assert.Equal(t, []string{"web install", "web start"}, f.calls)
	assert.Contains(t, out, "Register the runner: actr register"+f.flag()+"\nThen run: actr service install --headless"+f.flag()+"\n")

	require.NoError(t, os.WriteFile(filepath.Join(f.dir, ".runner"), []byte("{}"), 0o600))
	f.calls = nil
	out, err = f.run("--headless")
	require.NoError(t, err, out)
	assert.Contains(t, f.calls, "install")
	assert.Contains(t, f.calls, "start")
}

func TestHeadlessPutsWebConfigBackWhenInstallFails(t *testing.T) {
	f := newHeadlessFake(t)
	f.webInstallErr = errors.New("boom")
	_, err := f.run("--headless", "--public-url", "https://a.example")
	require.ErrorContains(t, err, "boom")
	assert.NoFileExists(t, filepath.Join(f.dir, config.WebConfigFile))

	path := filepath.Join(f.dir, config.WebConfigFile)
	old := []byte("# mine\nname: box\n")
	require.NoError(t, os.WriteFile(path, old, 0o600))
	for _, fail := range []func(){
		func() {},
		func() { serviceInstallFunc = func(string, ...string) error { return errors.New("boom") } },
	} {
		fail()
		_, err = f.run("--headless", "--public-url", "https://a.example")
		require.ErrorContains(t, err, "boom")
		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, old, got)
	}
}

func TestHeadlessMacNote(t *testing.T) {
	f := newHeadlessFake(t)
	headlessOS = "darwin"
	out, err := f.run("--headless", "--public-url", "https://a.example")
	require.NoError(t, err, out)
	assert.Contains(t, out, "only while you are logged in")
	headlessOS = "linux"
	out, err = f.run("--headless")
	require.NoError(t, err, out)
	assert.NotContains(t, out, "only while you are logged in")
}

func TestHeadlessStopsWhileRunnerStops(t *testing.T) {
	f := newHeadlessFake(t)
	f.runnerStatus = "stopping"
	_, err := f.run("--headless", "--public-url", "https://a.example")
	require.ErrorContains(t, err, "runner service is stopping")
	assert.Empty(t, f.calls)
}

func TestHeadlessIgnoresBlankToken(t *testing.T) {
	f := newHeadlessFake(t)
	require.NoError(t, config.SaveWebConfig(f.dir, config.WebYAMLConfig{AuthToken: "  "}))
	out, err := f.run("--headless", "--public-url", "https://a.example")
	require.NoError(t, err, out)
	assert.Contains(t, out, "actr_key_")
}

func TestWaitForHealthNeedsOwnDashboard(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	host, portText, err := net.SplitHostPort(srv.Listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)
	dir := t.TempDir()
	wait := func(port int) error {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		return waitForHealth(ctx, dir, host, port)
	}

	require.ErrorContains(t, wait(port), "not the dashboard of this config folder")
	for _, other := range []webPIDInfo{
		{PID: os.Getpid(), Port: port + 1, Host: host, Managed: true},
		{PID: os.Getpid(), Port: port, Host: "192.0.2.7", Managed: true},
		{PID: os.Getpid(), Port: port, Host: host},
	} {
		require.NoError(t, writeWebPIDInfo(dir, other))
		require.Error(t, wait(port), other)
	}
	require.NoError(t, writeWebPIDInfo(dir, webPIDInfo{PID: os.Getpid(), Port: port, Host: host, Managed: true}))
	require.NoError(t, wait(port))

	srv.Close()
	require.ErrorContains(t, wait(port), "did not answer within 4 seconds; check "+filepath.Join(dir, "web.log"))
}
