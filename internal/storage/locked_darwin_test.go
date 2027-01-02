package storage

import (
	"path/filepath"
	"syscall"
	"testing"

	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const userImmutable = 0x2 // UF_IMMUTABLE

// A folder that could not be deleted keeps its _temp folder, so that the next clean-up still knows it.
func TestFailedJobFolderCanBeTriedAgain(t *testing.T) {
	e := newEnv(t)
	locked := filepath.Join(e.work, done, "f")
	write(t, locked, "x")
	require.NoError(t, syscall.Chflags(locked, userImmutable))
	unlock := func() { _ = syscall.Chflags(locked, 0) }
	t.Cleanup(unlock)
	m := e.manager()

	assert.Equal(t, 1, cleanAll(t, m, web.StorageJobFolders).Failed)
	unlock()
	assert.Zero(t, cleanAll(t, m, web.StorageJobFolders).Failed)
	assert.False(t, exists(filepath.Join(e.work, done)))
}

func TestSafeRemoveAllReportsWhatItFreed(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "cache/big"), string(make([]byte, 64<<10)))
	locked := filepath.Join(dir, "cache/locked")
	write(t, locked, "x")
	require.NoError(t, syscall.Chflags(locked, userImmutable))
	t.Cleanup(func() { _ = syscall.Chflags(locked, 0) })

	freed, err := SafeRemoveAll(dir, "cache")
	assert.Error(t, err)
	assert.GreaterOrEqual(t, freed, int64(64<<10))
	assert.FileExists(t, locked)
}
