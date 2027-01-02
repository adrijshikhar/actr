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
	cargoFile := filepath.Join(cfgDir, "_cache", "repos", "aim", "cargo-target", "debug", "app")
	for _, p := range []string{goBuildFile, cargoFile} {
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
	assert.FileExists(t, cargoFile)

	// Real clean by --repo aim removes only aim cargo-target.
	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"cache", "clean", "--config-dir", cfgDir, "--repo", "aim"}, &stdout, &stderr)
	require.Equal(t, 0, code, stderr.String())
	assert.NoFileExists(t, cargoFile)
	assert.FileExists(t, goBuildFile)
}

func TestCacheCommand_CleanRefusesBusyDaemon(t *testing.T) {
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
