package history

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestRunnerEventStore(t *testing.T) *SQLiteStore {
	t.Helper()
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "history.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestRunnerEventsUpgradePreservesStepLogs(t *testing.T) {
	store := newTestRunnerEventStore(t)
	require.NoError(t, store.AppendStepLogs("job-mig", "step-1", []string{"alpha", "beta"}))
	_, err := store.db.Exec(`
		DROP TABLE runner_events;
		DROP TABLE runner_event_cursor;
		DELETE FROM schema_migrations WHERE version = 3;
	`)
	require.NoError(t, err)
	require.NoError(t, store.initSchema())

	logs, err := store.GetStepLogs("job-mig", "step-1")
	require.NoError(t, err)
	assert.Equal(t, []string{"alpha", "beta"}, logs)
	var version int
	require.NoError(t, store.db.QueryRow("SELECT MAX(version) FROM schema_migrations").Scan(&version))
	assert.Equal(t, 3, version)

	page, err := store.ListRunnerEvents(t.Context(), RunnerEventQuery{Limit: 150})
	require.NoError(t, err)
	assert.Empty(t, page.Events)
	addTestRunnerEvent(t, store, RunnerEvent{Runner: "daemon", Level: "info", Message: "Daemon started"}, false)
	require.NoError(t, store.initSchema())
	page, err = store.ListRunnerEvents(t.Context(), RunnerEventQuery{Limit: 150})
	require.NoError(t, err)
	require.Len(t, page.Events, 1)
	assert.Equal(t, "Daemon started", page.Events[0].Message)
}

func addTestRunnerEvent(t *testing.T, store *SQLiteStore, event RunnerEvent, repeated bool) {
	t.Helper()
	wasRepeated, err := store.RecordRunnerEvent(t.Context(), event)
	require.NoError(t, err)
	assert.Equal(t, repeated, wasRepeated)
}

func TestRunnerEventsRepeatRulesAndCursor(t *testing.T) {
	store := newTestRunnerEventStore(t)
	first := time.Now().UTC().Truncate(time.Second)
	addTestRunnerEvent(t, store, RunnerEvent{At: first, Runner: "one", Level: "warning", Message: "problem"}, false)
	addTestRunnerEvent(t, store, RunnerEvent{At: first, Runner: "two", Level: "error", Message: "problem"}, false)
	addTestRunnerEvent(t, store, RunnerEvent{At: first, Runner: "one", Level: "info", Message: "connected"}, false)

	page, err := store.ListRunnerEvents(t.Context(), RunnerEventQuery{Limit: 2})
	require.NoError(t, err)
	require.Len(t, page.Events, 2)
	assert.True(t, page.HasMore)
	assert.Equal(t, int64(3), page.Cursor)

	last := first.Add(time.Hour)
	addTestRunnerEvent(t, store, RunnerEvent{At: last, Runner: "one", Level: "warning", Message: "problem"}, true)
	changes, err := store.RunnerEventsSince(t.Context(), RunnerEventQuery{}, page.Cursor)
	require.NoError(t, err)
	require.Len(t, changes, 1)
	assert.Equal(t, int64(1), changes[0].ID)
	assert.Equal(t, 2, changes[0].Count)
	assert.Equal(t, first, changes[0].At)
	assert.Equal(t, last, changes[0].LastAt)

	addTestRunnerEvent(t, store, RunnerEvent{At: first.Add(3 * time.Hour), Runner: "one", Level: "warning", Message: "problem"}, false)
	addTestRunnerEvent(t, store, RunnerEvent{At: last, Runner: "two", Level: "warning", Message: "different"}, false)
	addTestRunnerEvent(t, store, RunnerEvent{At: last, Runner: "two", Level: "error", Message: "problem"}, false)
}

func TestRunnerEventsRetentionKeepsIDsAndCursorRising(t *testing.T) {
	store := newTestRunnerEventStore(t)
	now := time.Now().UTC()
	addTestRunnerEvent(t, store, RunnerEvent{At: now.Add(-runnerEventRetention - time.Second), Runner: "one", Level: "warning", Message: "stale"}, false)
	require.NoError(t, store.PruneRunnerEvents(t.Context(), now))
	addTestRunnerEvent(t, store, RunnerEvent{At: now, Runner: "one", Level: "warning", Message: "current"}, false)
	page, err := store.ListRunnerEvents(t.Context(), RunnerEventQuery{Limit: 150})
	require.NoError(t, err)
	require.Len(t, page.Events, 1)
	assert.Equal(t, int64(2), page.Events[0].ID)
	assert.Equal(t, int64(2), page.Cursor)

	_, err = store.db.Exec(`UPDATE sqlite_sequence SET seq = ? WHERE name = 'runner_events'`, runnerEventMaxRows+2)
	require.NoError(t, err)
	addTestRunnerEvent(t, store, RunnerEvent{At: now, Runner: "two", Level: "info", Message: "current"}, false)
	page, err = store.ListRunnerEvents(t.Context(), RunnerEventQuery{Limit: 150})
	require.NoError(t, err)
	require.Len(t, page.Events, 1)
	assert.Equal(t, int64(runnerEventMaxRows+3), page.Events[0].ID)
}

func TestRunnerEventWriterHasShortBusyTimeout(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.db")
	history, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = history.Close() }()
	writer, err := NewRunnerEventWriter(dbPath)
	require.NoError(t, err)
	defer func() { _ = writer.Close() }()

	lock, err := history.db.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = lock.Rollback() }()
	_, err = lock.Exec("UPDATE runner_event_cursor SET revision = 1")
	require.NoError(t, err)

	start := time.Now()
	_, err = writer.RecordRunnerEvent(context.Background(), RunnerEvent{Level: "info", Runner: "daemon", Message: "event"})
	require.ErrorContains(t, err, "SQLITE_BUSY")
	assert.Less(t, time.Since(start), time.Second)
	require.NoError(t, lock.Rollback())
	addTestRunnerEvent(t, writer, RunnerEvent{Level: "info", Runner: "daemon", Message: "retry"}, false)
}
