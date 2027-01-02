package history

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSQLiteStore_CompileTimeInterfaces(t *testing.T) {
	var _ Store = (*SQLiteStore)(nil)
	var _ LogStore = (*SQLiteStore)(nil)
	var _ Pruner = (*SQLiteStore)(nil)
	var _ io.Closer = (*SQLiteStore)(nil)
}

func TestSQLiteStore_Lifecycle(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_history.db")

	store, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	now := time.Now().UTC().Truncate(time.Second)
	meta := &monitor.RunMetadata{
		ID:          "job-101",
		RepoAlias:   "aim",
		RepoURL:     "https://github.com/adrijshikhar/aim",
		Name:        "Test (macOS)",
		Workflow:    "CI",
		Owner:       "adrijshikhar",
		Repo:        "aim",
		Status:      monitor.StatusRunning,
		StartedAt:   now,
		EndedAt:     now.Add(10 * time.Second),
		DurationSec: 10,
		Driver:      "host",
		Steps: []*monitor.StepMetadata{
			{
				ID:        "step-1",
				Name:      "Checkout code",
				Status:    monitor.StatusSuccess,
				StartedAt: now,
			},
			{
				ID:        "step-2",
				Name:      "Run tests",
				Status:    monitor.StatusRunning,
				StartedAt: now.Add(2 * time.Second),
			},
		},
	}

	err = store.RecordRun(meta)
	require.NoError(t, err)

	// Append initial log batch
	err = store.AppendStepLogs("job-101", "step-1", []string{"line 1", "line 2", "line 3"})
	require.NoError(t, err)

	// Append second log batch to verify line numbering continuity
	err = store.AppendStepLogs("job-101", "step-1", []string{"line 4", "line 5"})
	require.NoError(t, err)

	// Update run to success
	meta.Status = monitor.StatusSuccess
	meta.Steps[1].Status = monitor.StatusSuccess
	err = store.UpdateRun(meta)
	require.NoError(t, err)

	// Retrieve run
	gotRun, err := store.GetRun("job-101")
	require.NoError(t, err)
	require.Equal(t, "job-101", gotRun.ID)
	require.Equal(t, "aim", gotRun.RepoAlias)
	require.Equal(t, "https://github.com/adrijshikhar/aim", gotRun.RepoURL)
	require.Equal(t, "Test (macOS)", gotRun.Name)
	require.Equal(t, "CI", gotRun.Workflow)
	require.Equal(t, "adrijshikhar", gotRun.Owner)
	require.Equal(t, "aim", gotRun.Repo)
	require.Equal(t, monitor.StatusSuccess, gotRun.Status)
	require.Equal(t, "host", gotRun.Driver)
	require.Len(t, gotRun.Steps, 2)
	require.Equal(t, "step-1", gotRun.Steps[0].ID)
	require.Equal(t, "step-2", gotRun.Steps[1].ID)

	// Retrieve logs
	logs, err := store.GetStepLogs("job-101", "step-1")
	require.NoError(t, err)
	require.Equal(t, []string{"line 1", "line 2", "line 3", "line 4", "line 5"}, logs)

	// Test GetStepLogReader
	reader, err := store.GetStepLogReader("job-101", "step-1")
	require.NoError(t, err)
	defer func() { _ = reader.Close() }()
	content, err := io.ReadAll(reader)
	require.NoError(t, err)
	expectedContent := "line 1\nline 2\nline 3\nline 4\nline 5\n"
	require.Equal(t, expectedContent, string(content))

	// List runs
	runs, err := store.ListRuns(10)
	require.NoError(t, err)
	require.Len(t, runs, 1)
	require.Equal(t, "job-101", runs[0].ID)
	require.Equal(t, "aim", runs[0].RepoAlias)

	// Nonexistent run lookup returns ErrRunNotFound
	missingRun, err := store.GetRun("job-nonexistent")
	require.Nil(t, missingRun)
	require.Error(t, err)
	require.True(t, errors.Is(err, ErrRunNotFound), "expected errors.Is ErrRunNotFound, got: %v", err)
}

func TestSQLiteStore_Pruning(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_prune.db")

	store, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	now := time.Now().UTC()
	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("job-%d", i)
		stepID := fmt.Sprintf("step-%d", i)
		err := store.RecordRun(&monitor.RunMetadata{
			ID:        id,
			Name:      id,
			RepoAlias: "aim",
			Status:    monitor.StatusSuccess,
			StartedAt: now.Add(time.Duration(i) * time.Minute),
			EndedAt:   now.Add(time.Duration(i)*time.Minute + 5*time.Second),
			Steps: []*monitor.StepMetadata{
				{
					ID:        stepID,
					Name:      "step",
					Status:    monitor.StatusSuccess,
					StartedAt: now.Add(time.Duration(i) * time.Minute),
				},
			},
		})
		require.NoError(t, err)

		err = store.AppendStepLogs(id, stepID, []string{"log for " + id})
		require.NoError(t, err)
	}

	// Prune to keep 2 newest runs (job-4 and job-3)
	pruned, err := store.Prune(2)
	require.NoError(t, err)
	require.Equal(t, 3, pruned)

	runs, err := store.ListRuns(10)
	require.NoError(t, err)
	require.Len(t, runs, 2)
	require.Equal(t, "job-4", runs[0].ID)
	require.Equal(t, "job-3", runs[1].ID)

	// Verify cascade deletion: oldest runs and their steps and logs are gone
	for _, id := range []string{"job-0", "job-1", "job-2"} {
		_, err := store.GetRun(id)
		require.True(t, errors.Is(err, ErrRunNotFound))

		logs, err := store.GetStepLogs(id, "step-"+id[4:])
		require.NoError(t, err)
		require.Empty(t, logs)
	}
}

func TestSQLiteStore_ConcurrentAccess(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_concurrent.db")

	store, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	const numGoroutines = 10
	const logsPerGoroutine = 20

	now := time.Now().UTC()
	var wg sync.WaitGroup
	for i := 0; i < numGoroutines; i++ {
		jobID := fmt.Sprintf("job-concurrent-%d", i)
		stepID := "step-1"

		meta := &monitor.RunMetadata{
			ID:        jobID,
			RepoAlias: "concurrency-test",
			Name:      "test",
			Status:    monitor.StatusRunning,
			StartedAt: now,
			Steps: []*monitor.StepMetadata{
				{
					ID:        stepID,
					Name:      "step-1",
					Status:    monitor.StatusRunning,
					StartedAt: now,
				},
			},
		}
		require.NoError(t, store.RecordRun(meta))

		wg.Add(1)
		go func(jID, sID string) {
			defer wg.Done()
			for l := 0; l < logsPerGoroutine; l++ {
				appendErr := store.AppendStepLogs(jID, sID, []string{fmt.Sprintf("log entry %d", l)})
				if appendErr != nil {
					t.Errorf("AppendStepLogs failed for %s: %v", jID, appendErr)
					return
				}
			}
		}(jobID, stepID)
	}

	wg.Wait()

	// Verify all logs were recorded accurately
	for i := 0; i < numGoroutines; i++ {
		jobID := fmt.Sprintf("job-concurrent-%d", i)
		logs, err := store.GetStepLogs(jobID, "step-1")
		require.NoError(t, err)
		require.Len(t, logs, logsPerGoroutine)
	}
}

func TestSQLiteStore_RecoverInterruptedRuns(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_recovery.db")

	store, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	now := time.Now().UTC().Add(-10 * time.Minute)
	err = store.RecordRun(&monitor.RunMetadata{
		ID:        "job-crash-1",
		RepoAlias: "aim",
		Name:      "Crashed Run",
		Status:    monitor.StatusRunning,
		StartedAt: now,
		Steps: []*monitor.StepMetadata{
			{
				ID:        "step-crashed",
				Name:      "Build",
				Status:    monitor.StatusRunning,
				StartedAt: now,
			},
		},
	})
	require.NoError(t, err)

	recovered, err := store.RecoverInterruptedRuns()
	require.NoError(t, err)
	require.Equal(t, 1, recovered)

	run, err := store.GetRun("job-crash-1")
	require.NoError(t, err)
	require.Equal(t, StatusInterrupted, run.Status)
	require.False(t, run.EndedAt.IsZero())
	require.GreaterOrEqual(t, run.DurationSec, int64(600))
	require.Len(t, run.Steps, 1)
	require.Equal(t, StatusInterrupted, run.Steps[0].Status)
}

func TestSQLiteStore_HistoryStoreInterfaceMethods(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_historystore.db")

	store, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	now := time.Now().UTC().Truncate(time.Second)
	job := &monitor.JobInfo{
		ID:        "job-hs-1",
		RepoAlias: "aim",
		RepoURL:   "https://github.com/adrijshikhar/aim",
		Name:      "HistoryStore Test",
		Workflow:  "build.yml",
		Owner:     "adrijshikhar",
		Repo:      "aim",
		Status:    monitor.StatusRunning,
		StartedAt: now,
		Steps: []*monitor.StepInfo{
			{
				ID:        "step-1",
				Number:    1,
				Name:      "Setup",
				Status:    monitor.StatusRunning,
				StartedAt: now,
			},
		},
	}

	// 1. StartRun
	err = store.StartRun(job, nil, "docker")
	require.NoError(t, err)

	// 2. AppendStepLog (single line)
	err = store.AppendStepLog("job-hs-1", "step-1", "Starting setup...")
	require.NoError(t, err)

	// 3. FinishStep
	stepEnd := now.Add(5 * time.Second)
	err = store.FinishStep("job-hs-1", "step-1", "success", 0, stepEnd)
	require.NoError(t, err)

	// 4. FinishRun
	metrics := &monitor.RunMetricsSummary{
		PeakCPUPercent:  45.5,
		PeakRSSBytes:    1024 * 1024 * 128,
		TotalNetRxBytes: 5000,
		TotalNetTxBytes: 2000,
	}
	err = store.FinishRun("job-hs-1", monitor.StatusSuccess, metrics)
	require.NoError(t, err)

	// Verify run metadata
	run, err := store.GetRun("job-hs-1")
	require.NoError(t, err)
	require.Equal(t, monitor.StatusSuccess, run.Status)
	require.Equal(t, "docker", run.Driver)
	require.Equal(t, 45.5, run.MetricsSummary.PeakCPUPercent)
	require.Equal(t, uint64(1024*1024*128), run.MetricsSummary.PeakRSSBytes)
	require.Len(t, run.Steps, 1)
	require.Equal(t, monitor.StatusSuccess, run.Steps[0].Status)
	require.Equal(t, int64(5), run.Steps[0].DurationSec)

	// Verify logs
	logs, err := store.GetStepLogs("job-hs-1", "step-1")
	require.NoError(t, err)
	require.Equal(t, []string{"Starting setup..."}, logs)
}

func TestSQLiteStore_PruneDiskLimit(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "test_prune_disk.db")

	store, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	now := time.Now().UTC()
	for i := 1; i <= 5; i++ {
		runID := fmt.Sprintf("job-disk-%d", i)
		stepID := fmt.Sprintf("step-%d", i)
		started := now.Add(time.Duration(i) * time.Minute)
		ended := started.Add(10 * time.Second)

		err := store.RecordRun(&monitor.RunMetadata{
			ID:        runID,
			RepoAlias: "test",
			Name:      "disk test",
			Status:    monitor.StatusSuccess,
			StartedAt: started,
			EndedAt:   ended,
			Steps: []*monitor.StepMetadata{
				{
					ID:        stepID,
					Name:      stepID,
					Status:    monitor.StatusSuccess,
					StartedAt: started,
					EndedAt:   ended,
				},
			},
		})
		require.NoError(t, err)

		logs := make([]string, 10)
		for j := range logs {
			logs[j] = "0123456789"
		}
		require.NoError(t, store.AppendStepLogs(runID, stepID, logs))
	}

	// 5 runs * ~110 bytes = ~550 bytes. Prune with limit 250 bytes.
	pruned, err := store.Prune(10, 250)
	require.NoError(t, err)
	require.GreaterOrEqual(t, pruned, 3)

	runs, err := store.ListRuns(10)
	require.NoError(t, err)
	require.LessOrEqual(t, len(runs), 2)
}

func TestNewSQLiteStore_RestrictsDBFilePermissionsTo0600(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "history.db")
	s, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = s.Close() }()

	fi, err := os.Stat(dbPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
}

func TestSQLiteStore_QueryRunsAndCountByStatus(t *testing.T) {
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "query.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	base := time.Now().UTC().Add(-10 * time.Minute)
	seed := []struct {
		id     string
		repo   string
		alias  string
		status monitor.StepStatus
		offset time.Duration
	}{
		{"r1", "owner/alpha", "alpha", monitor.StatusSuccess, 1 * time.Minute},
		{"r2", "owner/alpha", "alpha", monitor.StatusRunning, 2 * time.Minute},
		{"r3", "owner/beta", "beta", monitor.StatusQueued, 3 * time.Minute},
		{"r4", "owner/alpha", "alpha", monitor.StatusFailed, 4 * time.Minute},
		{"r5", "owner/beta", "beta", monitor.StatusRunning, 5 * time.Minute},
	}
	for _, tc := range seed {
		require.NoError(t, store.RecordRun(&monitor.RunMetadata{
			ID:        tc.id,
			Name:      "job-" + tc.id,
			Repo:      tc.repo,
			RepoAlias: tc.alias,
			Status:    tc.status,
			StartedAt: base.Add(tc.offset),
		}))
	}

	queued, running, err := store.CountRunsByStatus()
	require.NoError(t, err)
	assert.Equal(t, 1, queued)
	assert.Equal(t, 2, running)

	runs, total, err := store.QueryRuns(2, 0, "alpha", "")
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	require.Len(t, runs, 2)
	assert.Equal(t, "r4", runs[0].ID)
	assert.Equal(t, "r2", runs[1].ID)

	runs, total, err = store.QueryRuns(2, 2, "owner/alpha", "")
	require.NoError(t, err)
	assert.Equal(t, 3, total)
	require.Len(t, runs, 1)
	assert.Equal(t, "r1", runs[0].ID)

	runs, total, err = store.QueryRuns(10, -5, "", string(monitor.StatusRunning))
	require.NoError(t, err)
	assert.Equal(t, 2, total)
	require.Len(t, runs, 2)
}

func TestSQLiteStore_CancelledStatusAndSearchQuery(t *testing.T) {
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "search.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	base := time.Now().UTC().Add(-10 * time.Minute)
	require.NoError(t, store.StartRun(&monitor.JobInfo{
		ID:        "run-cancel-1",
		Name:      "Deploy Staging",
		Workflow:  "CD Release Workflow",
		Repo:      "owner/app",
		Status:    monitor.StatusRunning,
		StartedAt: base,
	}, nil, "host"))
	require.NoError(t, store.FinishRun("run-cancel-1", monitor.StatusCancelled, nil))

	require.NoError(t, store.StartRun(&monitor.JobInfo{
		ID:        "run-fail-1",
		Name:      "Unit Tests",
		Workflow:  "CI_100%_Check",
		Repo:      "owner/app",
		Status:    monitor.StatusRunning,
		StartedAt: base.Add(time.Minute),
	}, nil, "host"))
	require.NoError(t, store.FinishRun("run-fail-1", monitor.StatusFailed, nil))

	// Existing failed row remains failed, cancelled row stays cancelled
	gotCancel, err := store.GetRun("run-cancel-1")
	require.NoError(t, err)
	assert.Equal(t, monitor.StatusCancelled, gotCancel.Status)

	gotFail, err := store.GetRun("run-fail-1")
	require.NoError(t, err)
	assert.Equal(t, monitor.StatusFailed, gotFail.Status)

	// Cancelled runs are not counted as queued or running
	queued, running, err := store.CountRunsByStatus()
	require.NoError(t, err)
	assert.Equal(t, 0, queued)
	assert.Equal(t, 0, running)

	// Filter by cancelled (and canceled spelling)
	for _, st := range []string{"cancelled", "canceled"} {
		runs, total, err := store.QueryRuns(10, 0, "", st)
		require.NoError(t, err)
		assert.Equal(t, 1, total)
		require.Len(t, runs, 1)
		assert.Equal(t, "run-cancel-1", runs[0].ID)
	}

	// Case-insensitive search matches workflow, name, and id
	runs, total, err := store.QueryRuns(10, 0, "", "", "release workflow")
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, runs, 1)
	assert.Equal(t, "run-cancel-1", runs[0].ID)

	// Supply decoys that would match if %, _ or the escape character were interpreted.
	require.NoError(t, store.RecordRun(&monitor.RunMetadata{
		ID: "literal-search", Workflow: `CI_101%_path\name`, StartedAt: base,
	}))
	for id, workflow := range map[string]string{
		"percent-decoy":    "CIx101x_road",
		"underscore-decoy": "CIx102xpathname",
		"escape-decoy":     "CI_80x-pathname",
	} {
		require.NoError(t, store.RecordRun(&monitor.RunMetadata{ID: id, Workflow: workflow, StartedAt: base}))
	}
	for _, query := range []string{"101%", "_path", `path\name`} {
		runs, total, err := store.QueryRuns(10, 0, "", "", query)
		require.NoError(t, err)
		require.Equal(t, 1, total)
		require.Len(t, runs, 1)
		assert.Equal(t, "literal-search", runs[0].ID)
	}
}

func TestSQLiteStore_StreamingReaderAndTail(t *testing.T) {
	store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "stream.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	lines := make([]string, 600)
	for i := range lines {
		lines[i] = fmt.Sprintf("line-%d", i)
	}
	require.NoError(t, store.AppendStepLogs("run-stream", "step-1", lines))

	tail, err := store.GetStepLogsTail("run-stream", "step-1", 3)
	require.NoError(t, err)
	assert.Equal(t, lines[597:], tail)

	rc, err := store.GetStepLogReader("run-stream", "step-1")
	require.NoError(t, err)
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(rc)
	require.NoError(t, err)
	assert.Equal(t, len(lines), len(strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")))

	meta, err := store.GetRun("run-stream")
	require.NoError(t, err)
	require.Len(t, meta.Steps, 1)
	assert.Equal(t, 600, meta.Steps[0].LogLines)
	assert.Equal(t, int64(len(data)), meta.Steps[0].LogBytes)
}

func TestSQLiteStore_MultiHandleAppendStepLogs(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "multi_handle.db")

	storeA, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = storeA.Close() }()

	storeB, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = storeB.Close() }()

	require.NoError(t, storeA.AppendStepLogs("job-multi", "step-1", []string{"line-1"}))
	require.NoError(t, storeB.AppendStepLogs("job-multi", "step-1", []string{"line-2"}))
	require.NoError(t, storeA.AppendStepLogs("job-multi", "step-1", []string{"line-3"}))

	logs, err := storeB.GetStepLogs("job-multi", "step-1")
	require.NoError(t, err)
	assert.Equal(t, []string{"line-1", "line-2", "line-3"}, logs)

	meta, err := storeA.GetRun("job-multi")
	require.NoError(t, err)
	require.Len(t, meta.Steps, 1)
	assert.Equal(t, 3, meta.Steps[0].LogLines)
}

func TestSQLiteStore_MigrationRepairsStaleLogTotalsWithoutVersionRow(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "migration_repair.db")

	store, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	require.NoError(t, store.AppendStepLogs("job-mig", "step-1", []string{"alpha", "beta"}))
	require.NoError(t, store.Close())

	// Simulate an interrupted migration where columns already exist with stale 0 totals
	// and the migration-completion row in schema_migrations is absent.
	rawDB, err := sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.Exec(`UPDATE steps SET log_bytes = 0, log_lines = 0; UPDATE runs SET log_bytes = 0; DELETE FROM schema_migrations WHERE version = 2;`)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())

	reopened, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)

	expectedBytes := int64(len("alpha") + 1 + len("beta") + 1)
	var runLogBytes int64
	err = reopened.db.QueryRow(`SELECT log_bytes FROM runs WHERE id = 'job-mig'`).Scan(&runLogBytes)
	require.NoError(t, err)
	assert.Equal(t, expectedBytes, runLogBytes)

	meta, err := reopened.GetRun("job-mig")
	require.NoError(t, err)
	require.Len(t, meta.Steps, 1)
	assert.Equal(t, 2, meta.Steps[0].LogLines)
	assert.Equal(t, expectedBytes, meta.Steps[0].LogBytes)

	var v2Count int
	err = reopened.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = 2`).Scan(&v2Count)
	require.NoError(t, err)
	assert.Equal(t, 1, v2Count)
	require.NoError(t, reopened.Close())

	// Once version 2 is recorded, reopening must not re-run the backfill.
	rawDB, err = sql.Open("sqlite", dbPath)
	require.NoError(t, err)
	_, err = rawDB.Exec(`UPDATE runs SET log_bytes = 999 WHERE id = 'job-mig'`)
	require.NoError(t, err)
	require.NoError(t, rawDB.Close())

	reopenedAgain, err := NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = reopenedAgain.Close() }()
	err = reopenedAgain.db.QueryRow(`SELECT log_bytes FROM runs WHERE id = 'job-mig'`).Scan(&runLogBytes)
	require.NoError(t, err)
	assert.Equal(t, int64(999), runLogBytes)
}

func TestGetStepLogsRange_SQLiteAndDisk(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		store, err := NewSQLiteStore(filepath.Join(t.TempDir(), "history.db"))
		require.NoError(t, err)
		defer func() { _ = store.Close() }()

		require.NoError(t, store.StartRun(&monitor.JobInfo{ID: "r1", Name: "R1", Status: monitor.StatusRunning, StartedAt: time.Now()}, nil, "host"))
		require.NoError(t, store.AppendStepLogs("r1", "s1", []string{"l0", "l1", "l2", "l3", "l4"}))

		lines, total, err := store.GetStepLogsRange("r1", "s1", 1, 2)
		require.NoError(t, err)
		assert.Equal(t, 5, total)
		assert.Equal(t, []string{"l1", "l2"}, lines)

		lines, total, err = store.GetStepLogsRange("r1", "s1", 5, 2)
		require.NoError(t, err)
		assert.Equal(t, 5, total)
		assert.Empty(t, lines)

		lines, total, err = store.GetStepLogsRange("r1", "s1", 3, 0)
		require.NoError(t, err)
		assert.Equal(t, 5, total)
		assert.Equal(t, []string{"l3", "l4"}, lines)
	})

	t.Run("disk", func(t *testing.T) {
		store, err := NewDiskStore(t.TempDir())
		require.NoError(t, err)
		defer func() { _ = store.Close() }()

		for _, l := range []string{"d0", "d1", "d2", "d3", "d4"} {
			require.NoError(t, store.AppendStepLog("r1", "s1", l))
		}

		lines, total, err := store.GetStepLogsRange("r1", "s1", 2, 2)
		require.NoError(t, err)
		assert.Equal(t, 5, total)
		assert.Equal(t, []string{"d2", "d3"}, lines)

		lines, total, err = store.GetStepLogsRange("r1", "s1", 10, 2)
		require.NoError(t, err)
		assert.Equal(t, 5, total)
		assert.Empty(t, lines)

		lines, total, err = store.GetStepLogsRange("r1", "missing", 0, 2)
		require.NoError(t, err)
		assert.Equal(t, 0, total)
		assert.Empty(t, lines)
	})
}
