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
