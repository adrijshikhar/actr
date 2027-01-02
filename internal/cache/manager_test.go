package cache

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type managerTestHolder struct{}

func (managerTestHolder) Hold(time.Duration) (int, int) { return 0, 0 }
func (managerTestHolder) Release()                      {}

func TestManager_StatusAndCleanWithDaemonHold(t *testing.T) {
	cfgDir, err := os.MkdirTemp("", "actr-cm")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(cfgDir) })

	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte("cache:\n  isolate: true\n"), 0o600))
	goBuild := filepath.Join(cfgDir, "_cache", "global", "go-build", "a.o")
	writeSizedFile(t, goBuild, 4096)

	srv := monitor.NewServer(filepath.Join(cfgDir, "daemon.sock"), "test-daemon")
	srv.SetHolder(managerTestHolder{})
	require.NoError(t, srv.Start())
	t.Cleanup(func() { _ = srv.Stop() })

	mgr := NewManager(ManagerOptions{
		ConfigDir:     cfgDir,
		SockPath:      filepath.Join(cfgDir, "daemon.sock"),
		HoldTTL:       10 * time.Second,
		RenewInterval: 20 * time.Millisecond,
		CallTimeout:   time.Second,
	})

	status, err := mgr.Status(context.Background())
	require.NoError(t, err)
	assert.True(t, status.Isolate)
	assert.Positive(t, status.TotalCacheBytes)

	// Invalid kind maps to ErrCacheInvalidRequest.
	_, err = mgr.Clean(context.Background(), web.CacheCleanRequest{Kind: "yarn"})
	require.ErrorIs(t, err, web.ErrCacheInvalidRequest)

	// Dry-run preserves files.
	dryRes, err := mgr.Clean(context.Background(), web.CacheCleanRequest{DryRun: true, Kind: "go-build"})
	require.NoError(t, err)
	assert.True(t, dryRes.DryRun)
	assert.FileExists(t, goBuild)

	// Real clean deletes target while holding daemon.
	cleanRes, err := mgr.Clean(context.Background(), web.CacheCleanRequest{Kind: "go-build"})
	require.NoError(t, err)
	assert.False(t, cleanRes.DryRun)
	assert.Positive(t, cleanRes.TotalFreedBytes)
	assert.NoFileExists(t, goBuild)
}

func TestManager_CleanMapsBusyAndLockedErrors(t *testing.T) {
	cfgDir, err := os.MkdirTemp("", "actr-cmb")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(cfgDir) })

	srv := monitor.NewServer(filepath.Join(cfgDir, "daemon.sock"), "test-daemon")
	require.NoError(t, srv.Start())
	t.Cleanup(func() { _ = srv.Stop() })

	srv.Publish(monitor.Event{
		Type:  monitor.EventJobStart,
		JobID: "job-1",
		Job:   &monitor.JobInfo{ID: "job-1", Name: "build", Status: monitor.StatusRunning, StartedAt: time.Now()},
	})
	require.Eventually(t, func() bool {
		snap, err := monitor.NewClient(filepath.Join(cfgDir, "daemon.sock")).GetSnapshot(context.Background())
		return err == nil && len(snap.ActiveJobs) == 1
	}, time.Second, 10*time.Millisecond)

	mgr := NewManager(ManagerOptions{
		ConfigDir: cfgDir,
		SockPath:  filepath.Join(cfgDir, "daemon.sock"),
	})
	_, err = mgr.Clean(context.Background(), web.CacheCleanRequest{})
	require.ErrorIs(t, err, web.ErrCacheJobsRunning)

	// Locked daemon without reachable socket -> ErrCacheDaemonUnknown.
	lockedDir := t.TempDir()
	lockedMgr := NewManager(ManagerOptions{
		ConfigDir:    lockedDir,
		SockPath:     filepath.Join(lockedDir, "daemon.sock"),
		DaemonLocked: func() (bool, error) { return true, nil },
	})
	_, err = lockedMgr.Clean(context.Background(), web.CacheCleanRequest{})
	require.ErrorIs(t, err, web.ErrCacheDaemonUnknown)
}
