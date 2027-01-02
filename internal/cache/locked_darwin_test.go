package cache

import (
	"context"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/adrijshikhar/actr/internal/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const userImmutable = 0x2 // UF_IMMUTABLE

func lock(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, syscall.Chflags(path, userImmutable))
	t.Cleanup(func() { _ = syscall.Chflags(path, 0) })
}

func TestClean_GoesOnWhenACacheCannotBeRenamed(t *testing.T) {
	cfgDir, files := limitedSetup(t, "max_disk_mb: 1")
	lock(t, filepath.Dir(files["go-build"]))

	rep, err := Clean(context.Background(), CleanOptions{ConfigDir: cfgDir})
	require.Error(t, err)
	require.NotNil(t, rep)
	assert.Len(t, rep.Targets, 3)
	assert.FileExists(t, files["go-build"])
	assert.NoFileExists(t, files["npm"])
}

func TestPrune_GoesOnWhenACacheCannotBeDeletedAndTriesAgain(t *testing.T) {
	cfgDir, files := limitedSetup(t, "max_disk_mb: 1")
	global := filepath.Join(cfgDir, "_cache", "global")
	lock(t, files["go-build"])

	rep, err := Prune(context.Background(), PruneOptions{ConfigDir: cfgDir})
	require.Error(t, err)
	require.NotNil(t, rep)
	assert.NoFileExists(t, files["npm"])
	left := storage.SetAsideLeftovers(global)
	require.Len(t, left, 1)

	require.NoError(t, syscall.Chflags(filepath.Join(global, left[0], "f"), 0))
	_, err = Prune(context.Background(), PruneOptions{ConfigDir: cfgDir})
	require.NoError(t, err)
	assert.Empty(t, storage.SetAsideLeftovers(global))
}
