package history

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"
)

const (
	runnerEventRetention   = 30 * 24 * time.Hour
	runnerEventMaxRows     = 50000
	runnerEventRepeatAge   = 3 * time.Hour
	RunnerEventStreamBatch = 500
)

type RunnerEvent struct {
	ID      int64     `json:"id"`
	At      time.Time `json:"at"`
	LastAt  time.Time `json:"last_at"`
	Level   string    `json:"level"`
	Runner  string    `json:"runner"`
	Message string    `json:"message"`
	Count   int       `json:"count"`
	RunID   string    `json:"run_id"`
}

type RunnerEventQuery struct {
	Before int64
	After  int64
	Runner string
	Level  string
	Search string
	Limit  int
}

type RunnerEventPage struct {
	Events  []RunnerEvent `json:"events"`
	HasMore bool          `json:"has_more"`
	Cursor  int64         `json:"cursor"`
}

type RunnerEventChange struct {
	RunnerEvent
	Cursor int64 `json:"-"`
}

func migrateRunnerEvents(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS runner_events (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			at INTEGER NOT NULL,
			last_at INTEGER NOT NULL,
			level TEXT NOT NULL CHECK (level IN ('info', 'warning', 'error')),
			runner TEXT NOT NULL,
			message TEXT NOT NULL,
			search_text TEXT NOT NULL,
			count INTEGER NOT NULL DEFAULT 1,
			run_id TEXT NOT NULL DEFAULT '',
			revision INTEGER NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_runner_events_runner_id ON runner_events(runner, id);
		CREATE INDEX IF NOT EXISTS idx_runner_events_level_id ON runner_events(level, id);
		CREATE INDEX IF NOT EXISTS idx_runner_events_revision ON runner_events(revision);
		CREATE INDEX IF NOT EXISTS idx_runner_events_at ON runner_events(at);
		CREATE TABLE IF NOT EXISTS runner_event_cursor (
			id INTEGER PRIMARY KEY CHECK (id = 1),
			revision INTEGER NOT NULL
		);
		INSERT OR IGNORE INTO runner_event_cursor (id, revision) VALUES (1, 0);
		INSERT OR IGNORE INTO schema_migrations (version, applied_at) VALUES (3, CURRENT_TIMESTAMP);
	`)
	if err != nil {
		return fmt.Errorf("migrate runner events: %w", err)
	}
	return nil
}

// RecordRunnerEvent inserts a masked event or increments its existing repeat count.
func (s *SQLiteStore) RecordRunnerEvent(ctx context.Context, event RunnerEvent) (bool, error) {
	ctx, cancel := withQueryTimeout(ctx)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()

	var revision int64
	err = tx.QueryRowContext(ctx, `UPDATE runner_event_cursor SET revision = revision + 1 WHERE id = 1 RETURNING revision`).Scan(&revision)
	if err != nil {
		return false, err
	}
	if event.At.IsZero() {
		event.At = time.Now()
	}
	at := event.At.UnixNano()
	if event.Level == "warning" || event.Level == "error" {
		repeated, err := repeatRunnerEvent(ctx, tx, event, revision)
		if repeated || err != nil {
			if err != nil {
				return false, err
			}
			return true, tx.Commit()
		}
	}
	lastAt := at
	if !event.LastAt.IsZero() {
		lastAt = max(at, event.LastAt.UnixNano())
	}
	insert, err := tx.ExecContext(ctx, `
		INSERT INTO runner_events (at, last_at, level, runner, message, search_text, count, run_id, revision)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, at, lastAt, event.Level, event.Runner, event.Message, strings.ToLower(event.Message), max(1, event.Count), event.RunID, revision)
	if err != nil {
		return false, err
	}
	id, err := insert.LastInsertId()
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM runner_events WHERE id <= ?`, id-runnerEventMaxRows); err != nil {
		return false, err
	}
	return false, tx.Commit()
}

func repeatRunnerEvent(ctx context.Context, tx *sql.Tx, event RunnerEvent, revision int64) (bool, error) {
	at := event.At.UnixNano()
	result, err := tx.ExecContext(ctx, `
		UPDATE runner_events SET count = count + 1, last_at = MAX(last_at, ?), revision = ?
		WHERE id = (SELECT id FROM runner_events WHERE runner = ? AND level != 'info' ORDER BY id DESC LIMIT 1)
			AND message = ? AND at > ? AND at <= ?
	`, at, revision, event.Runner, event.Message, event.At.Add(-runnerEventRepeatAge).UnixNano(), at)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

func (s *SQLiteStore) PruneRunnerEvents(ctx context.Context, now time.Time) error {
	ctx, cancel := withQueryTimeout(ctx)
	defer cancel()
	_, err := s.db.ExecContext(ctx, `
		DELETE FROM runner_events WHERE at < ? OR id <= (SELECT MAX(id) - ? FROM runner_events)
	`, now.Add(-runnerEventRetention).UnixNano(), runnerEventMaxRows)
	return err
}

const runnerEventCursorQuery = `SELECT revision FROM runner_event_cursor WHERE id = 1`

func (s *SQLiteStore) RunnerEventCursor(ctx context.Context) (int64, error) {
	ctx, cancel := withQueryTimeout(ctx)
	defer cancel()
	var cursor int64
	err := s.db.QueryRowContext(ctx, runnerEventCursorQuery).Scan(&cursor)
	return cursor, err
}

func (s *SQLiteStore) ListRunnerEvents(ctx context.Context, q RunnerEventQuery) (RunnerEventPage, error) {
	ctx, cancel := withQueryTimeout(ctx)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return RunnerEventPage{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var cursor int64
	if err := tx.QueryRowContext(ctx, runnerEventCursorQuery).Scan(&cursor); err != nil {
		return RunnerEventPage{}, err
	}
	where, args := runnerEventFilters(q)
	order := "id DESC"
	if q.After > 0 {
		order = "id ASC"
	}
	limit := min(max(q.Limit, 1), 500)
	changes, err := readRunnerEvents(ctx, tx, where, order, append(args, limit+1))
	if err != nil {
		return RunnerEventPage{}, err
	}
	hasMore := len(changes) > limit
	changes = changes[:min(len(changes), limit)]
	if q.After == 0 {
		slices.Reverse(changes)
	}
	events := make([]RunnerEvent, 0, len(changes))
	for _, change := range changes {
		events = append(events, change.RunnerEvent)
	}
	return RunnerEventPage{Events: events, HasMore: hasMore, Cursor: cursor}, tx.Commit()
}

func (s *SQLiteStore) RunnerEventsSince(ctx context.Context, q RunnerEventQuery, cursor int64) ([]RunnerEventChange, error) {
	ctx, cancel := withQueryTimeout(ctx)
	defer cancel()
	where, args := runnerEventFilters(q)
	return readRunnerEvents(ctx, s.db, where+" AND revision > ?", "revision ASC", append(args, cursor, RunnerEventStreamBatch))
}

func runnerEventFilters(q RunnerEventQuery) (string, []any) {
	var parts []string
	var args []any
	if q.Before > 0 {
		parts = append(parts, "id < ?")
		args = append(args, q.Before)
	}
	if q.After > 0 {
		parts = append(parts, "id > ?")
		args = append(args, q.After)
	}
	if q.Runner != "" {
		parts = append(parts, "runner = ?")
		args = append(args, q.Runner)
	}
	switch q.Level {
	case "warning":
		parts = append(parts, "level IN ('warning', 'error')")
	case "error":
		parts = append(parts, "level = 'error'")
	}
	if q.Search != "" {
		parts = append(parts, "instr(search_text, ?) > 0")
		args = append(args, strings.ToLower(q.Search))
	}
	return strings.Join(append([]string{"1 = 1"}, parts...), " AND "), args
}

type runnerEventQuerier interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func readRunnerEvents(ctx context.Context, db runnerEventQuerier, where, order string, args []any) ([]RunnerEventChange, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, at, last_at, level, runner, message, count, run_id, revision
		FROM runner_events WHERE `+where+` ORDER BY `+order+` LIMIT ?
	`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var changes []RunnerEventChange
	for rows.Next() {
		var change RunnerEventChange
		var at, lastAt int64
		err := rows.Scan(&change.ID, &at, &lastAt, &change.Level, &change.Runner, &change.Message, &change.Count, &change.RunID, &change.Cursor)
		if err != nil {
			return nil, err
		}
		change.At = time.Unix(0, at).UTC()
		change.LastAt = time.Unix(0, lastAt).UTC()
		changes = append(changes, change)
	}
	return changes, rows.Err()
}
