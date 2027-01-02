package monitor

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func shortSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "ret")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return filepath.Join(dir, "d.sock")
}

func TestSetRetention(t *testing.T) {
	socket := shortSocket(t)
	server := NewServer(socket, "test").WithTelemetryRetention(123, time.Hour)
	require.NoError(t, server.Start())
	t.Cleanup(func() { _ = server.Stop() })
	client := NewClient(socket)

	require.NoError(t, client.SetRetention(t.Context(), RetentionLimits{MaxRuns: 7, MaxDiskBytes: 1024, MaxTelemetryDays: 2}))
	server.mu.RLock()
	assert.Equal(t, 7, server.maxRuns)
	assert.Equal(t, int64(1024), server.maxDiskBytes)
	assert.Equal(t, 123, server.maxTelemetryRows)
	assert.Equal(t, 48*time.Hour, server.maxTelemetryAge)
	server.mu.RUnlock()

	err := client.SetRetention(t.Context(), RetentionLimits{MaxRuns: 0, MaxDiskBytes: 1, MaxTelemetryDays: 1})
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrNoDaemon)
}

func TestSetRetentionNoDaemon(t *testing.T) {
	err := NewClient(shortSocket(t)).SetRetention(t.Context(), RetentionLimits{MaxRuns: 1, MaxDiskBytes: 1, MaxTelemetryDays: 1})
	require.ErrorIs(t, err, ErrNoDaemon)
}
