package main

import (
	"context"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDemoStorageCleanUp(t *testing.T) {
	demo := newDemoStorageManager().(*demoStorageManager)
	demo.duration = time.Millisecond
	ctx := context.Background()
	require.NoError(t, demo.CleanUp(ctx, []web.StorageItemID{web.StorageJobFolders}))
	require.Eventually(t, func() bool {
		status, err := demo.Status(ctx)
		return err == nil && status.CleanUp.State == "done"
	}, time.Second, time.Millisecond)
	status, err := demo.Status(ctx)
	require.NoError(t, err)
	assert.Zero(t, status.Items[0].Bytes)
	assert.EqualValues(t, 2_200_000_000, status.CleanUp.FreedBytes)
}

func TestDaemonLocked(t *testing.T) {
	dir := t.TempDir()
	held, err := daemonLocked(dir)
	require.NoError(t, err)
	assert.False(t, held)
	lock, err := acquireFileLock(dir + "/daemon.lock") // the probe released it
	require.NoError(t, err)
	defer func() { assert.NoError(t, lock.Release()) }()
	held, err = daemonLocked(dir)
	require.NoError(t, err)
	assert.True(t, held)
}

func TestDemoBuildCaches(t *testing.T) {
	demo := newDemoStorageManager().(*demoStorageManager)
	demo.duration = time.Millisecond
	ctx := t.Context()
	status, err := demo.Status(ctx)
	require.NoError(t, err)
	require.NotNil(t, status.SeparateCaches)
	assert.True(t, *status.SeparateCaches)
	assert.Equal(t, web.StorageItem{ID: web.StorageBuildCaches, Bytes: 3_400_000_000}, status.Items[3])

	require.NoError(t, demo.SetSeparateCaches(ctx, false))
	status, err = demo.Status(ctx)
	require.NoError(t, err)
	assert.False(t, *status.SeparateCaches)
}

func TestDemoCacheLimit(t *testing.T) {
	demo := newDemoLimitsManager()
	limits, err := demo.Limits(t.Context())
	require.NoError(t, err)
	assert.EqualValues(t, 20, limits.MaxCacheGB)

	var removed, seven int64 = 0, 7
	for _, step := range []struct {
		save *int64
		want int64
	}{{nil, 20}, {&removed, 0}, {nil, 0}, {&seven, 7}} {
		saved, err := demo.Save(t.Context(), &limits, step.save)
		require.NoError(t, err)
		assert.Equal(t, step.want, saved.MaxCacheGB)
		now, err := demo.Limits(t.Context())
		require.NoError(t, err)
		assert.Equal(t, step.want, now.MaxCacheGB)
	}
}
