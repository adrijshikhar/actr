//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/storage"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The page's build caches are the ones of `actr cache clean`, held the same way.
func TestStorageManagerBuildCaches(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, name := range []string{"PNPM_HOME", "GOCACHE", "GOMODCACHE", "npm_config_cache", "npm_config_store_dir", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(name, "")
	}
	dir, err := os.MkdirTemp("", "st") // socket paths have a short limit
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	file := filepath.Join(dir, "_cache", "global", "npm", "f")
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, os.WriteFile(file, make([]byte, 64<<10), 0o644))

	manager := newStorageManager(dir, monitor.NewClient(filepath.Join(dir, "daemon.sock"))).(*storage.Manager)
	item := func() web.StorageItem {
		_, err := manager.Status(t.Context())
		require.NoError(t, err)
		manager.Wait()
		status, err := manager.Status(t.Context())
		require.NoError(t, err)
		return status.Items[3]
	}
	assert.GreaterOrEqual(t, item().Bytes, int64(64<<10))
	assert.FileExists(t, file, "measuring deletes nothing")

	// A daemon that holds its lock but does not answer may run a job.
	lock, err := acquireFileLock(filepath.Join(dir, "daemon.lock"))
	require.NoError(t, err)
	freed, failed, err := cleanBuildCaches(t.Context(), dir)
	require.Error(t, err)
	assert.Zero(t, freed)
	assert.Zero(t, failed)
	assert.FileExists(t, file)
	require.NoError(t, lock.Release())

	require.NoError(t, manager.CleanUp(t.Context(), []web.StorageItemID{web.StorageBuildCaches}))
	manager.Wait()
	assert.NoFileExists(t, file)
	assert.Zero(t, item().Bytes)
}

func TestCleanBuildCachesWithARunningJob(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir, err := os.MkdirTemp("", "st")
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	server := monitor.NewServer(filepath.Join(dir, "daemon.sock"), "test")
	server.SetHolder(&jobsHolder{active: 1})
	require.NoError(t, server.Start())
	t.Cleanup(func() { assert.NoError(t, server.Stop()) })

	_, _, err = cleanBuildCaches(t.Context(), dir)
	assert.ErrorIs(t, err, web.ErrStorageJobsRunning)
}
