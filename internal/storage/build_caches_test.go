//go:build !windows

package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeCaches stands for the caches, which this package cannot reach itself.
type fakeCaches struct {
	bytes, freed int64
	failed       int
	err          error
	cleans       int
}

func (c *fakeCaches) manager(e *env) *Manager {
	m := e.manager()
	m.opts.CacheSize = func(context.Context) (int64, error) { return c.bytes, nil }
	m.opts.CleanCaches = func(context.Context) (int64, int, error) {
		c.cleans++
		c.bytes -= c.freed
		return c.freed, c.failed, c.err
	}
	return m
}

func scanned(t *testing.T, m *Manager) web.StorageStatus {
	t.Helper()
	_, err := m.Status(t.Context())
	require.NoError(t, err)
	m.Wait()
	status, err := m.Status(t.Context())
	require.NoError(t, err)
	return status
}

func TestBuildCachesSize(t *testing.T) {
	e := newEnv(t)
	status := scanned(t, (&fakeCaches{bytes: 1 << 30}).manager(e))
	require.Len(t, status.Items, 5)
	assert.Equal(t, web.StorageItem{ID: web.StorageBuildCaches, Bytes: 1 << 30}, status.Items[3])
	assert.Equal(t, web.StorageDaemonLog, status.Items[4].ID)
	assert.Greater(t, status.TotalBytes, int64(1<<30))

	e.jobs = []*monitor.JobInfo{{ID: longID}}
	status = scanned(t, (&fakeCaches{bytes: 5}).manager(e))
	assert.Equal(t, "jobs_running", status.Items[3].Blocked)
	assert.ErrorIs(t, (&fakeCaches{}).manager(e).CleanUp(t.Context(), []web.StorageItemID{web.StorageBuildCaches}), web.ErrStorageJobsRunning)
}

func TestBuildCachesCleanUp(t *testing.T) {
	tests := []struct {
		name         string
		caches       fakeCaches
		state, error string
		freed        int64
		failed       int
		left         int64
	}{
		{"clean", fakeCaches{bytes: 100, freed: 100}, "done", "", 100, 0, 0},
		{"a job started", fakeCaches{bytes: 100, err: fmt.Errorf("hold: %w", web.ErrStorageJobsRunning)}, "failed", "A job started, so some files were kept.", 0, 0, 100},
		{"part stays", fakeCaches{bytes: 100, freed: 60, failed: 2, err: errors.New("no")}, "done", "", 60, 2, 40},
		{"nothing deleted", fakeCaches{bytes: 100, err: errors.New("no")}, "failed", "The build caches could not be deleted.", 0, 0, 100},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			// No work folder is needed for the caches: a broken config must not stop them.
			write(t, filepath.Join(e.config, "config.yaml"), "repos: [\n")
			caches := tc.caches
			m := caches.manager(e)
			scanned(t, m)
			result := cleanAll(t, m, web.StorageBuildCaches)
			m.Wait()

			assert.Equal(t, 1, caches.cleans)
			assert.Equal(t, tc.state, result.State)
			assert.Equal(t, tc.error, result.Error)
			assert.Equal(t, tc.freed, result.FreedBytes)
			assert.Equal(t, tc.failed, result.Failed)
			assert.Equal(t, tc.left, scanned(t, m).Items[3].Bytes)
		})
	}
}

func TestSeparateCaches(t *testing.T) {
	e := newEnv(t)
	m := e.manager()
	status := scanned(t, m)
	require.NotNil(t, status.SeparateCaches)
	assert.False(t, *status.SeparateCaches)
	assert.Zero(t, status.Items[3].Bytes)

	require.NoError(t, m.SetSeparateCaches(t.Context(), true))
	assert.True(t, *scanned(t, m).SeparateCaches)

	require.NoError(t, os.WriteFile(filepath.Join(e.config, "config.yaml"), []byte("cache: [\n"), 0o600))
	assert.Nil(t, scanned(t, m).SeparateCaches)
	assert.Error(t, m.SetSeparateCaches(t.Context(), false))
}
