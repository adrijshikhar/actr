package history

import (
	"context"
	"database/sql"
	"fmt"
	"slices"

	"github.com/adrijshikhar/actr/internal/monitor"
)

// PreviewPrune counts the runs that Prune would delete now. It changes nothing.
func (s *SQLiteStore) PreviewPrune(maxRuns int, maxDiskBytes int64) (int, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids, err := s.prunableRuns(context.Background(), maxRuns, maxDiskBytes)
	return len(ids), err
}

type finishedRun struct {
	id       string
	logBytes int64
}

// prunableRuns is the one selection behind Prune and PreviewPrune, oldest first.
// Both rules apply: first the run count, then the log size of what is left.
// Running and queued runs are never selected; their logs still count into the size.
func (s *SQLiteStore) prunableRuns(ctx context.Context, maxRuns int, maxDiskBytes int64) ([]string, error) {
	finished, total, err := s.finishedRuns(ctx)
	if err != nil {
		return nil, err
	}
	keep := len(finished)
	if maxRuns > 0 {
		keep = min(keep, maxRuns)
	}
	for _, run := range finished[keep:] {
		total -= run.logBytes
	}
	for maxDiskBytes > 0 && total > maxDiskBytes && keep > 0 {
		keep--
		total -= finished[keep].logBytes
	}
	ids := make([]string, 0, len(finished)-keep)
	for _, run := range finished[keep:] {
		ids = append(ids, run.id)
	}
	slices.Reverse(ids)
	return ids, nil
}

// finishedRuns returns the runs that may be deleted, newest first, and the log size of all runs.
// One statement reads both, so that they agree while the daemon writes.
func (s *SQLiteStore) finishedRuns(ctx context.Context) ([]finishedRun, int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, log_bytes, status, ended_at FROM runs ORDER BY started_at DESC, id DESC
	`)
	if err != nil {
		return nil, 0, fmt.Errorf("query runs for prune: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var finished []finishedRun
	var total int64
	for rows.Next() {
		var run finishedRun
		var status monitor.StepStatus
		var endedAt sql.NullTime
		if err := rows.Scan(&run.id, &run.logBytes, &status, &endedAt); err != nil {
			return nil, 0, fmt.Errorf("scan run for prune: %w", err)
		}
		total += run.logBytes
		if endedAt.Valid && status != monitor.StatusRunning && status != monitor.StatusQueued {
			finished = append(finished, run)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read runs for prune: %w", err)
	}
	return finished, total, nil
}
