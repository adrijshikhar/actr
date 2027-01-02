package history

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/stretchr/testify/require"
)

func TestQueryRunsEndedSinceFiltersRowsAndTotal(t *testing.T) {
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "history.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })

	cutoff := time.Date(2027, 1, 2, 0, 0, 0, 123000000, time.UTC)
	for index, run := range []struct {
		id     string
		status monitor.StepStatus
		ended  time.Time
	}{
		{"at-cutoff-with-offset", monitor.StatusFailed, cutoff.In(time.FixedZone("EST", -5*60*60))},
		{"after-cutoff", monitor.StatusFailed, cutoff.Add(time.Hour)},
		{"before-cutoff", monitor.StatusFailed, cutoff.Add(-time.Nanosecond)},
		{"no-end-time", monitor.StatusFailed, time.Time{}},
		{"successful", monitor.StatusSuccess, cutoff.Add(time.Hour)},
	} {
		require.NoError(t, store.RecordRun(&monitor.RunMetadata{
			ID: run.id, Status: run.status, Workflow: "Tests",
			StartedAt: cutoff.Add(-time.Duration(index+1) * time.Hour),
			EndedAt:   run.ended,
		}))
	}

	for offset, wantID := range []string{"at-cutoff-with-offset", "after-cutoff"} {
		runs, total, err := store.QueryRunsEndedSinceContext(t.Context(), 1, offset, "", "failed", "tests", cutoff)
		require.NoError(t, err)
		require.Equal(t, 2, total)
		require.Len(t, runs, 1)
		require.Equal(t, wantID, runs[0].ID)
	}
}
