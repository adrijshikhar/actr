//go:build !windows

package storage

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetAside(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "go-mod/pkg/mod/f.go"), "x")
	// Go's module cache holds read-only folders.
	for _, ro := range []string{"go-mod/pkg/mod", "go-mod/pkg", "go-mod"} {
		require.NoError(t, os.Chmod(filepath.Join(dir, ro), 0o555))
	}

	first, err := SetAside(dir, "go-mod")
	require.NoError(t, err)
	assert.False(t, exists(filepath.Join(dir, "go-mod")))
	assert.FileExists(t, filepath.Join(dir, first, "pkg/mod/f.go"))

	second, err := SetAside(dir, first)
	require.NoError(t, err)
	assert.NotEqual(t, first, second)
	assert.Equal(t, len(first), len(second), "the name must not grow each time")
	assert.Equal(t, []string{second}, SetAsideLeftovers(dir))

	freed, err := SafeRemoveAll(dir, second)
	require.NoError(t, err)
	assert.Positive(t, freed)
	assert.Empty(t, SetAsideLeftovers(dir))
}

// A hard link shares its mode with the file outside, so a file keeps its mode.
func TestSafeRemoveAllLeavesTheModeOfAHardLinkedFile(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "outside")
	write(t, outside, "x")
	require.NoError(t, os.Chmod(outside, 0o444))
	ro := filepath.Join(dir, "go-mod")
	require.NoError(t, os.Mkdir(ro, 0o755))
	require.NoError(t, os.Link(outside, filepath.Join(ro, "f")))
	require.NoError(t, os.Chmod(ro, 0o555))

	_, err := SafeRemoveAll(dir, "go-mod")
	require.NoError(t, err)
	assert.False(t, exists(ro))
	info, err := os.Stat(outside)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o444), info.Mode().Perm())
}

func TestSetAsideRefuses(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "dir")
	write(t, filepath.Join(dir, "sub/inner/f"), "x")
	write(t, filepath.Join(dir, "file"), "x")
	write(t, filepath.Join(base, "outside/f"), "x")
	require.NoError(t, os.Symlink(filepath.Join(base, "outside"), filepath.Join(dir, "link")))
	require.NoError(t, os.Symlink(dir, filepath.Join(base, "linked")))

	for _, name := range []string{"", ".", "..", "sub/inner", "sub/", "../outside", "link", "file"} {
		_, err := SetAside(dir, name)
		assert.Error(t, err, name)
		assert.NotErrorIs(t, err, fs.ErrNotExist, name)
	}
	_, err := SetAside(filepath.Join(base, "linked"), "sub")
	assert.Error(t, err)
	_, err = SetAside(dir, "nowhere")
	assert.ErrorIs(t, err, fs.ErrNotExist)
	_, err = SetAside(filepath.Join(base, "nowhere"), "sub")
	assert.ErrorIs(t, err, fs.ErrNotExist)

	assert.FileExists(t, filepath.Join(dir, "sub/inner/f"))
	assert.FileExists(t, filepath.Join(base, "outside/f"))
}

func TestSetAsideLeftoversTakesOnlyItsOwn(t *testing.T) {
	dir := t.TempDir()
	const made = ".npm.delete-0123456789abcdef"
	for _, name := range []string{made, "npm", "notes.delete-me", ".npm.delete-xyz", "x.delete-0123456789abcdef"} {
		write(t, filepath.Join(dir, name, "f"), "x")
	}
	write(t, filepath.Join(dir, ".file.delete-0123456789abcdef"), "x")
	assert.Equal(t, []string{made}, SetAsideLeftovers(dir))
	assert.Empty(t, SetAsideLeftovers(filepath.Join(dir, "nowhere")))
}
