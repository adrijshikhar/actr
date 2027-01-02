package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRotateLogIfExceeds_BelowAndMissingAndSymlink(t *testing.T) {
	dir := t.TempDir()

	// Missing file -> no-op.
	rotated, freed, err := RotateLogIfExceeds(filepath.Join(dir, "missing.log"), 100)
	require.NoError(t, err)
	assert.False(t, rotated)
	assert.Zero(t, freed)

	// Disabled maxBytes <= 0 -> no-op.
	logPath := filepath.Join(dir, "daemon.log")
	require.NoError(t, os.WriteFile(logPath, bytes.Repeat([]byte("a"), 200), 0o600))
	rotated, freed, err = RotateLogIfExceeds(logPath, 0)
	require.NoError(t, err)
	assert.False(t, rotated)
	assert.Zero(t, freed)

	// Size <= maxBytes -> no-op.
	rotated, freed, err = RotateLogIfExceeds(logPath, 200)
	require.NoError(t, err)
	assert.False(t, rotated)
	assert.Zero(t, freed)
	assert.NoFileExists(t, logPath+".1")

	// Symlink logPath -> skipped safely.
	symLog := filepath.Join(dir, "sym.log")
	require.NoError(t, os.Symlink(logPath, symLog))
	rotated, freed, err = RotateLogIfExceeds(symLog, 10)
	require.NoError(t, err)
	assert.False(t, rotated)
	assert.Zero(t, freed)

	// Directory -> skipped safely.
	subDir := filepath.Join(dir, "dir.log")
	require.NoError(t, os.Mkdir(subDir, 0o755))
	rotated, freed, err = RotateLogIfExceeds(subDir, 10)
	require.NoError(t, err)
	assert.False(t, rotated)
	assert.Zero(t, freed)
}

func TestRotateLogIfExceeds_PreservesOpenFileDescriptorAndOverwritesSingleBackup(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "daemon.log")
	backupPath := logPath + ".1"

	// Simulate launchd holding an open O_APPEND write descriptor to daemon.log.
	fd, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	require.NoError(t, err)
	defer func() { _ = fd.Close() }()

	beforeStat, err := os.Lstat(logPath)
	require.NoError(t, err)

	newest := bytes.Repeat([]byte("A"), 100)
	chunk1 := append(bytes.Repeat([]byte("a"), 156), newest...)
	_, err = fd.Write(chunk1)
	require.NoError(t, err)

	rotated, freed, err := RotateLogIfExceeds(logPath, 100)
	require.NoError(t, err)
	assert.True(t, rotated)
	assert.Equal(t, int64(256), freed)

	// Inode must be unchanged and current log truncated to 0.
	afterStat, err := os.Lstat(logPath)
	require.NoError(t, err)
	assert.True(t, os.SameFile(beforeStat, afterStat))
	assert.Equal(t, int64(0), afterStat.Size())

	b1, err := os.ReadFile(backupPath)
	require.NoError(t, err)
	assert.Equal(t, newest, b1, "the old log is never larger than the limit")
	bInfo, err := os.Lstat(backupPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), bInfo.Mode().Perm())

	// Subsequent writes through the existing launchd fd land in the same daemon.log.
	chunk2 := bytes.Repeat([]byte("B"), 150)
	_, err = fd.Write(chunk2)
	require.NoError(t, err)

	cur, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Equal(t, chunk2, cur)

	// Second rotation overwrites .1 with the end of chunk2 and truncates daemon.log again.
	rotated, freed, err = RotateLogIfExceeds(logPath, 100)
	require.NoError(t, err)
	assert.True(t, rotated)
	assert.Equal(t, int64(150), freed)

	b2, err := os.ReadFile(backupPath)
	require.NoError(t, err)
	assert.Equal(t, chunk2[50:], b2)

	cur2, err := os.ReadFile(logPath)
	require.NoError(t, err)
	assert.Empty(t, cur2)
}

func TestRotateLogIfExceeds_RejectsSymlinkBackup(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "daemon.log")
	target := filepath.Join(dir, "outside.txt")
	require.NoError(t, os.WriteFile(logPath, bytes.Repeat([]byte("x"), 200), 0o600))
	require.NoError(t, os.WriteFile(target, []byte("keep"), 0o600))
	require.NoError(t, os.Symlink(target, logPath+".1"))

	rotated, _, err := RotateLogIfExceeds(logPath, 100)
	require.Error(t, err)
	assert.False(t, rotated)
	got, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "keep", string(got))
}
