package history_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seedPruneRuns adds runs oldest first; every run has one step with sizes[i] bytes of log.
func seedPruneRuns(t *testing.T, statuses []monitor.StepStatus, sizes []int) *history.SQLiteStore {
	t.Helper()
	store, err := history.NewSQLiteStore(filepath.Join(t.TempDir(), "history.db"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() })
	base := time.Now().UTC().Add(-time.Hour)
	for i, status := range statuses {
		id := fmt.Sprintf("run-%03d", i)
		run := &monitor.RunMetadata{
			ID: id, Name: id, Status: status, StartedAt: base.Add(time.Duration(i) * time.Second),
			Steps: []*monitor.StepMetadata{{ID: "s", Name: "s"}},
		}
		if status != monitor.StatusRunning && status != monitor.StatusQueued {
			run.EndedAt = run.StartedAt.Add(time.Second)
		}
		require.NoError(t, store.RecordRun(run))
		require.NoError(t, store.AppendStepLogs(id, "s", []string{strings.Repeat("x", sizes[i]-1)}))
	}
	return store
}

func TestPreviewPruneEqualsPrune(t *testing.T) {
	const ok, run, queued = monitor.StatusSuccess, monitor.StatusRunning, monitor.StatusQueued
	shapes := map[string]struct {
		statuses []monitor.StepStatus
		sizes    []int
	}{
		"finished only":    {[]monitor.StepStatus{ok, ok, ok, ok, ok}, []int{10, 20, 30, 40, 50}},
		"active mixed in":  {[]monitor.StepStatus{run, ok, queued, ok, ok, run}, []int{500, 10, 10, 10, 10, 10}},
		"big newest":       {[]monitor.StepStatus{ok, ok, ok}, []int{1, 1, 100}},
		"nothing finished": {[]monitor.StepStatus{run, queued}, []int{100, 100}},
		"empty":            {nil, nil},
	}
	for name, shape := range shapes {
		for _, maxRuns := range []int{0, 1, 2, 4, 100} {
			for _, maxBytes := range []int64{0, 1, 25, 60, 120, 1 << 30} {
				t.Run(fmt.Sprintf("%s/%d/%d", name, maxRuns, maxBytes), func(t *testing.T) {
					store := seedPruneRuns(t, shape.statuses, shape.sizes)
					want, err := store.PreviewPrune(maxRuns, maxBytes)
					require.NoError(t, err)
					before, err := store.ListRuns(0)
					require.NoError(t, err)
					require.Len(t, before, len(shape.statuses), "preview changes nothing")

					got, err := store.Prune(maxRuns, maxBytes)
					require.NoError(t, err)
					assert.Equal(t, want, got)
					after, err := store.ListRuns(0)
					require.NoError(t, err)
					assert.Len(t, after, len(shape.statuses)-got)
					assert.Equal(t, activeCount(before), activeCount(after), "active runs stay")
					again, err := store.PreviewPrune(maxRuns, maxBytes)
					require.NoError(t, err)
					assert.Zero(t, again)
				})
			}
		}
	}
}

func TestPruneBothRulesKeepsNewest(t *testing.T) {
	const ok = monitor.StatusSuccess
	store := seedPruneRuns(t, []monitor.StepStatus{ok, ok, ok, ok, ok}, []int{10, 10, 10, 10, 10})
	n, err := store.Prune(3, 25)
	require.NoError(t, err)
	assert.Equal(t, 3, n)
	left, err := store.ListRuns(0)
	require.NoError(t, err)
	require.Len(t, left, 2)
	assert.Equal(t, "run-004", left[0].ID)
	assert.Equal(t, "run-003", left[1].ID)
}

func TestPruneManyRuns(t *testing.T) {
	statuses := make([]monitor.StepStatus, 450)
	sizes := make([]int, len(statuses))
	for i := range statuses {
		statuses[i], sizes[i] = monitor.StatusSuccess, 4
	}
	store := seedPruneRuns(t, statuses, sizes)
	n, err := store.Prune(0, 8)
	require.NoError(t, err)
	assert.Equal(t, 448, n)
	lines, err := store.GetStepLogs("run-000", "s")
	require.NoError(t, err)
	assert.Empty(t, lines, "logs go with their run")
}

func activeCount(runs []*monitor.RunSummary) (n int) {
	for _, r := range runs {
		if r.Status == monitor.StatusRunning || r.Status == monitor.StatusQueued {
			n++
		}
	}
	return n
}
