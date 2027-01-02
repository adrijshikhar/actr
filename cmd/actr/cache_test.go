package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/cache"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCacheCommand_StatusAndClean(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	for _, name := range []string{"PNPM_HOME", "GOCACHE", "GOMODCACHE", "npm_config_cache",
		"npm_config_store_dir", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(name, "")
	}
	cfgYAML := `version: "1"
global:
  cache:
    isolate: true
repos:
  aim:
    url: https://github.com/example/aim
`
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(cfgYAML), 0o600))

	goBuildFile := filepath.Join(cfgDir, "_cache", "global", "go-build", "a.o")
	npmFile := filepath.Join(cfgDir, "_cache", "global", "npm", "a.tgz")
	for _, p := range []string{goBuildFile, npmFile} {
		require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
		require.NoError(t, os.WriteFile(p, make([]byte, 4096), 0o644))
	}

	// Status --json
	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"cache", "status", "--config-dir", cfgDir, "--json"}, &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())

	var statusRep cache.StatusReport
	require.NoError(t, json.Unmarshal(stdout.Bytes(), &statusRep))
	assert.True(t, statusRep.Isolate)
	assert.Positive(t, statusRep.TotalCacheBytes)

	// Human-readable status
	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"cache", "status", "--config-dir", cfgDir}, &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())
	assert.Contains(t, stdout.String(), "Isolation:  enabled")
	assert.Contains(t, stdout.String(), "go-build")

	// Dry-run clean keeps files.
	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"cache", "clean", "--config-dir", cfgDir, "--dry-run"}, &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())
	assert.Contains(t, stdout.String(), "Dry run")
	assert.FileExists(t, goBuildFile)
	assert.FileExists(t, npmFile)

	// Real clean by --kind npm removes only the npm cache.
	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"cache", "clean", "--config-dir", cfgDir, "--kind", "npm"}, &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())
	assert.NoFileExists(t, npmFile)
	assert.FileExists(t, goBuildFile)
}

func TestCacheCommand_CleanRefusesBusyDaemon(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfgDir, err := os.MkdirTemp("", "actr-c")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(cfgDir) })

	goBuildFile := filepath.Join(cfgDir, "_cache", "global", "go-build", "a.o")
	require.NoError(t, os.MkdirAll(filepath.Dir(goBuildFile), 0o755))
	require.NoError(t, os.WriteFile(goBuildFile, []byte("cached"), 0o644))

	srv := monitor.NewServer(filepath.Join(cfgDir, "daemon.sock"), "test-daemon")
	require.NoError(t, srv.Start())
	t.Cleanup(func() { _ = srv.Stop() })

	srv.Publish(monitor.Event{
		Type:  monitor.EventJobStart,
		JobID: "job-running",
		Job:   &monitor.JobInfo{ID: "job-running", Name: "build", Status: monitor.StatusRunning, StartedAt: time.Now()},
	})
	require.Eventually(t, func() bool {
		snap, err := monitor.NewClient(filepath.Join(cfgDir, "daemon.sock")).GetSnapshot(context.Background())
		return err == nil && len(snap.ActiveJobs) == 1
	}, time.Second, 10*time.Millisecond)

	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"cache", "clean", "--config-dir", cfgDir}, &stdout, &stderr)
	require.NotEqual(t, 0, code)
	assert.Contains(t, strings.ToLower(stderr.String()), "active job")
	assert.FileExists(t, goBuildFile)

	// Dry-run still succeeds with a warning on stderr.
	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"cache", "clean", "--config-dir", cfgDir, "--dry-run"}, &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())
	assert.Contains(t, stderr.String(), "Warning: daemon has 1 active job(s) running")
}

func TestCacheCommand_CleanRefusesLockedDaemonWithoutSocket(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfgDir := t.TempDir()
	goBuildFile := filepath.Join(cfgDir, "_cache", "global", "go-build", "a.o")
	require.NoError(t, os.MkdirAll(filepath.Dir(goBuildFile), 0o755))
	require.NoError(t, os.WriteFile(goBuildFile, []byte("cached"), 0o644))

	lock, err := acquireFileLock(filepath.Join(cfgDir, "daemon.lock"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = lock.Release() })

	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"cache", "clean", "--config-dir", cfgDir}, &stdout, &stderr)
	require.NotEqual(t, 0, code)
	assert.Contains(t, stderr.String(), "daemon lock is held")
	assert.FileExists(t, goBuildFile)

	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"cache", "clean", "--config-dir", cfgDir, "--dry-run"}, &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())
	assert.Contains(t, stderr.String(), "Warning: daemon lock is held")
}

type jobsHolder struct {
	active   int
	released int
}

func (h *jobsHolder) Hold(time.Duration) (int, int) { return h.active, 0 }
func (h *jobsHolder) Release()                      { h.released++ }

// cleanWithDaemon runs `cache clean` against a daemon socket on a go-build and an npm cache.
func cleanWithDaemon(t *testing.T, holder monitor.Holder) (code int, stderr, goBuildFile string) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	cfgDir, err := os.MkdirTemp("", "actr-c")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(cfgDir) })
	goBuildFile = filepath.Join(cfgDir, "_cache", "global", "go-build", "a.o")
	require.NoError(t, os.MkdirAll(filepath.Dir(goBuildFile), 0o755))
	require.NoError(t, os.WriteFile(goBuildFile, []byte("cached"), 0o644))

	srv := monitor.NewServer(filepath.Join(cfgDir, "daemon.sock"), "test-daemon")
	srv.SetHolder(holder)
	require.NoError(t, srv.Start())
	t.Cleanup(func() { _ = srv.Stop() })

	var out, errOut bytes.Buffer
	code = dispatchWithContext(context.Background(), []string{"cache", "clean", "--config-dir", cfgDir}, &out, &errOut)
	return code, errOut.String(), goBuildFile
}

func TestCacheCommand_CleanHoldsAndReleases(t *testing.T) {
	holder := &jobsHolder{}
	code, stderr, goBuildFile := cleanWithDaemon(t, holder)
	require.Equal(t, 0, code, stderr)
	assert.Equal(t, 1, holder.released)
	assert.NoFileExists(t, goBuildFile)
}

func TestCacheCommand_CleanRefusesWhenTheHoldReportsJobs(t *testing.T) {
	holder := &jobsHolder{active: 2}
	code, stderr, goBuildFile := cleanWithDaemon(t, holder)
	require.NotEqual(t, 0, code)
	assert.Contains(t, stderr, "cannot clean caches while daemon has 2 active job(s) running; wait for jobs to finish or use --dry-run")
	assert.Equal(t, 1, holder.released)
	assert.FileExists(t, goBuildFile)
}

func TestCacheCommand_HoldBusyIsErrBusy(t *testing.T) {
	cfgDir, err := os.MkdirTemp("", "actr-c")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(cfgDir) })
	srv := monitor.NewServer(filepath.Join(cfgDir, "daemon.sock"), "test-daemon")
	srv.SetHolder(&jobsHolder{active: 1})
	require.NoError(t, srv.Start())
	t.Cleanup(func() { _ = srv.Stop() })

	_, err = cacheCleanHold(cfgDir)(context.Background())
	assert.ErrorIs(t, err, cache.ErrBusy)
}

func TestCacheCommand_CleanPrintsReportAndError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfgDir := t.TempDir()
	global := filepath.Join(cfgDir, "_cache", "global")
	require.NoError(t, os.MkdirAll(filepath.Join(global, "npm"), 0o755))
	require.NoError(t, os.Symlink(t.TempDir(), filepath.Join(global, "go-build")))

	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"cache", "clean", "--config-dir", cfgDir}, &stdout, &stderr)
	require.NotEqual(t, 0, code)
	assert.Contains(t, stdout.String(), "npm")
	assert.Contains(t, stderr.String(), "symlink")
	assert.NoDirExists(t, filepath.Join(global, "npm"))
}

func TestCacheCommand_CleanRefusesAnEmptyKind(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	cfgDir := t.TempDir()
	npm := filepath.Join(cfgDir, "_cache", "global", "npm")
	require.NoError(t, os.MkdirAll(npm, 0o755))

	for _, kind := range []string{"", "  "} {
		var stdout, stderr bytes.Buffer
		code := dispatchWithContext(context.Background(), []string{"cache", "clean", "--config-dir", cfgDir, "--kind", kind}, &stdout, &stderr)
		assert.NotEqual(t, 0, code)
		assert.Contains(t, stderr.String(), "--kind")
		assert.DirExists(t, npm)
	}
}

func TestPrintCacheClean_SaysWhatWasNotDeleted(t *testing.T) {
	report := &cache.CleanReport{Targets: []cache.CleanedTarget{{Kind: "npm"}, {Kind: "pnpm", Deleted: true}}}
	var out bytes.Buffer
	require.NoError(t, printCacheClean(&out, report))
	assert.Contains(t, out.String(), "npm (not deleted)")
	assert.NotContains(t, out.String(), "pnpm (not deleted)")

	out.Reset()
	report.DryRun = true
	require.NoError(t, printCacheClean(&out, report))
	assert.NotContains(t, out.String(), "not deleted")
}
