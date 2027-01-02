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

type pruneRecorder struct {
	HistoryStore
	TelemetryStore
	runs int
	age  time.Duration
}

func (*pruneRecorder) FinishRun(string, StepStatus, *RunMetricsSummary) error { return nil }

func (p *pruneRecorder) Prune(maxRuns int, _ ...int64) (int, error) {
	p.runs = maxRuns
	return 0, nil
}

func (p *pruneRecorder) PruneTelemetry(_ int, maxAge time.Duration) (int, error) {
	p.age = maxAge
	return 0, nil
}

func TestQueuedPruneUsesLimitsOfWhenItRuns(t *testing.T) {
	server := NewServer(shortSocket(t), "test").WithRetention(2, 1024).WithTelemetryRetention(10, time.Hour)
	store := &pruneRecorder{}
	server.mu.Lock()
	tasks := server.applyJobFinishLocked(Event{Type: EventJobFinish, JobID: "j"}, store)
	server.mu.Unlock()
	require.Len(t, tasks, 2)

	server.WithRetention(9, 2048).WithTelemetryRetention(10, 5*time.Hour)
	tasks[1].fn()
	assert.Equal(t, 9, store.runs)
	assert.Equal(t, 5*time.Hour, store.age)
}
