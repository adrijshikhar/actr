package history

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/monitor"
)

var (
	_ Store                  = (*SQLiteStore)(nil)
	_ LogStore               = (*SQLiteStore)(nil)
	_ Pruner                 = (*SQLiteStore)(nil)
	_ monitor.TelemetryStore = (*SQLiteStore)(nil)
	_ io.Closer              = (*SQLiteStore)(nil)
)

var (
	// ErrRunNotFound indicates that a requested run was not found in the SQLite store.
	ErrRunNotFound = errors.New("history run not found")
)

// SQLiteStore provides pure-Go SQLite persistence for run metadata and step logs.
type SQLiteStore struct {
	db *sql.DB
	mu sync.RWMutex
}

const defaultQueryTimeout = 15 * time.Second

func withQueryTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, defaultQueryTimeout)
}

// NewSQLiteStore initializes a pure-Go SQLite storage engine at dbPath.
// Parent directories are created automatically if they do not exist.
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	return newSQLiteStore(dbPath, 5000)
}

// NewRunnerEventWriter opens a separate connection with a short lock wait for daemon events.
func NewRunnerEventWriter(dbPath string) (*SQLiteStore, error) {
	return newSQLiteStore(dbPath, 50)
}

func newSQLiteStore(dbPath string, busyTimeoutMS int) (*SQLiteStore, error) {
	if dbPath == "" {
		return nil, errors.New("dbPath cannot be empty")
	}

	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil {
		return nil, fmt.Errorf("failed to create sqlite directory %s: %w", filepath.Dir(dbPath), err)
	}

	u := url.URL{
		Scheme:   "file",
		Path:     filepath.ToSlash(dbPath),
		RawQuery: fmt.Sprintf("_pragma=busy_timeout(%d)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)", busyTimeoutMS),
	}
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		dir := filepath.Dir(dbPath)
		if err := os.MkdirAll(dir, 0700); err != nil {
			return nil, fmt.Errorf("create sqlite database dir: %w", err)
		}
		f, err := os.OpenFile(dbPath, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, fmt.Errorf("create sqlite database file with 0600 permissions: %w", err)
		}
		_ = f.Close()
		_ = os.Chmod(dbPath, 0600)
	}

	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite database at %s: %w", dbPath, err)
	}

	// Set single-connection pool to serialize writes and eliminate SQLITE_BUSY concurrency conflicts.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	store := &SQLiteStore{
		db: db,
	}

	if err := store.initSchema(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to initialize sqlite schema: %w", err)
	}

	// Restrict file permissions to user-only read/write after schema creation creates dbPath on disk.
	if dbPath != ":memory:" && !strings.HasPrefix(dbPath, "file:") {
		_ = os.Chmod(dbPath, 0600)
		_ = os.Chmod(dbPath+"-wal", 0600)
		_ = os.Chmod(dbPath+"-shm", 0600)
	}

	return store, nil
}

func (s *SQLiteStore) initSchema() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Explicitly enforce foreign key constraints
	if _, err := s.db.ExecContext(ctx, "PRAGMA foreign_keys = ON;"); err != nil {
		return fmt.Errorf("enable foreign keys: %w", err)
	}

	schema := `
	CREATE TABLE IF NOT EXISTS runs (
		id TEXT PRIMARY KEY,
		repo_alias TEXT NOT NULL DEFAULT '',
		repo_url TEXT NOT NULL DEFAULT '',
		name TEXT NOT NULL DEFAULT '',
		workflow TEXT NOT NULL DEFAULT '',
		owner TEXT NOT NULL DEFAULT '',
		repo TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT '',
		started_at DATETIME NOT NULL,
		ended_at DATETIME,
		duration_sec INTEGER NOT NULL DEFAULT 0,
		driver TEXT NOT NULL DEFAULT '',
		limits_json TEXT,
		peak_cpu_percent REAL NOT NULL DEFAULT 0,
		peak_rss_bytes INTEGER NOT NULL DEFAULT 0,
		total_net_rx_bytes INTEGER NOT NULL DEFAULT 0,
		total_net_tx_bytes INTEGER NOT NULL DEFAULT 0,
		total_disk_write_bytes INTEGER NOT NULL DEFAULT 0,
		step_count INTEGER NOT NULL DEFAULT 0,
		log_bytes INTEGER NOT NULL DEFAULT 0,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS steps (
		id TEXT NOT NULL,
		run_id TEXT NOT NULL,
		step_index INTEGER NOT NULL DEFAULT 0,
		name TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT '',
		started_at DATETIME,
		ended_at DATETIME,
		duration_sec INTEGER NOT NULL DEFAULT 0,
		exit_code INTEGER NOT NULL DEFAULT 0,
		log_bytes INTEGER NOT NULL DEFAULT 0,
		log_lines INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY (run_id, id),
		FOREIGN KEY (run_id) REFERENCES runs(id) ON DELETE CASCADE
	);

	CREATE TABLE IF NOT EXISTS step_logs (
		run_id TEXT NOT NULL,
		step_id TEXT NOT NULL,
		line_num INTEGER NOT NULL,
		log_line TEXT NOT NULL,
		PRIMARY KEY (run_id, step_id, line_num),
		FOREIGN KEY (run_id, step_id) REFERENCES steps(run_id, id) ON DELETE CASCADE
	);

	CREATE INDEX IF NOT EXISTS idx_runs_repo_started ON runs(repo_alias, started_at DESC);
	CREATE INDEX IF NOT EXISTS idx_runs_started ON runs(started_at DESC);
	CREATE INDEX IF NOT EXISTS idx_step_logs_lookup ON step_logs(run_id, step_id, line_num ASC);

	CREATE TABLE IF NOT EXISTS telemetry_samples (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		run_id TEXT NOT NULL DEFAULT '',
		repo_alias TEXT NOT NULL DEFAULT '',
		timestamp DATETIME NOT NULL,
		pid INTEGER NOT NULL DEFAULT 0,
		pgid INTEGER NOT NULL DEFAULT 0,
		process_count INTEGER NOT NULL DEFAULT 0,
		thread_count INTEGER NOT NULL DEFAULT 0,
		step_name TEXT NOT NULL DEFAULT '',
		step_elapsed_sec INTEGER NOT NULL DEFAULT 0,
		step_cpu_percent REAL NOT NULL DEFAULT 0,
		step_rss_bytes INTEGER NOT NULL DEFAULT 0,
		step_working_set_bytes INTEGER NOT NULL DEFAULT 0,
		cpu_throttled_sec REAL NOT NULL DEFAULT 0,
		disk_used_bytes INTEGER NOT NULL DEFAULT 0,
		disk_free_bytes INTEGER NOT NULL DEFAULT 0,
		disk_total_bytes INTEGER NOT NULL DEFAULT 0,
		disk_used_ratio REAL NOT NULL DEFAULT 0,
		disk_write_rate INTEGER NOT NULL DEFAULT 0,
		disk_read_rate INTEGER NOT NULL DEFAULT 0,
		disk_written_bytes INTEGER NOT NULL DEFAULT 0,
		disk_inodes_free INTEGER NOT NULL DEFAULT 0,
		net_rx_rate INTEGER NOT NULL DEFAULT 0,
		net_tx_rate INTEGER NOT NULL DEFAULT 0,
		net_rx_bytes INTEGER NOT NULL DEFAULT 0,
		net_tx_bytes INTEGER NOT NULL DEFAULT 0,
		host_cpu_percent REAL NOT NULL DEFAULT 0,
		host_mem_used INTEGER NOT NULL DEFAULT 0,
		host_mem_total INTEGER NOT NULL DEFAULT 0,
		host_load_1m REAL NOT NULL DEFAULT 0,
		host_temp_celsius REAL NOT NULL DEFAULT 0,
		thermal_zone TEXT NOT NULL DEFAULT '',
		battery_percent INTEGER,
		battery_temp_celsius REAL NOT NULL DEFAULT 0,
		battery_charging INTEGER,
		cpu_freq_mhz REAL NOT NULL DEFAULT 0,
		cpu_freq_max_mhz REAL NOT NULL DEFAULT 0,
		cpu_hw_max_mhz REAL NOT NULL DEFAULT 0,
		cpu_throttle_ratio REAL NOT NULL DEFAULT 0,
		cgroup_throttled_count INTEGER NOT NULL DEFAULT 0,
		cgroup_throttled_sec REAL NOT NULL DEFAULT 0,
		trace_id TEXT NOT NULL DEFAULT '',
		span_id TEXT NOT NULL DEFAULT ''
	);

	CREATE INDEX IF NOT EXISTS idx_telemetry_run_ts ON telemetry_samples(run_id, timestamp ASC);
	CREATE INDEX IF NOT EXISTS idx_telemetry_ts ON telemetry_samples(timestamp DESC);

	CREATE TABLE IF NOT EXISTS schema_migrations (
		version INTEGER PRIMARY KEY,
		applied_at DATETIME NOT NULL
	);
	`

	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("exec schema ddl: %w", err)
	}

	// Backward-compatible schema migrations executed atomically inside a single transaction.
	// Version 2 tracks log_bytes/log_lines columns and completion of the full backfill so
	// interrupted or partial migrations re-run until completion is committed.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := s.ensureColumnTx(ctx, tx, "runs", "limits_json", "TEXT"); err != nil {
		return err
	}

	var v2Applied int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM schema_migrations WHERE version = 2").Scan(&v2Applied); err != nil {
		return fmt.Errorf("check schema_migrations version 2: %w", err)
	}
	if v2Applied == 0 {
		if err := s.ensureColumnTx(ctx, tx, "runs", "log_bytes", "INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
		if err := s.ensureColumnTx(ctx, tx, "steps", "log_bytes", "INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
		if err := s.ensureColumnTx(ctx, tx, "steps", "log_lines", "INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE steps SET
				log_lines = COALESCE((SELECT COUNT(*) FROM step_logs WHERE step_logs.run_id = steps.run_id AND step_logs.step_id = steps.id), 0),
				log_bytes = COALESCE((SELECT SUM(LENGTH(CAST(log_line AS BLOB)) + 1) FROM step_logs WHERE step_logs.run_id = steps.run_id AND step_logs.step_id = steps.id), 0)
		`); err != nil {
			return fmt.Errorf("backfill steps log stats: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE runs SET
				log_bytes = COALESCE((SELECT SUM(log_bytes) FROM steps WHERE steps.run_id = runs.id), 0)
		`); err != nil {
			return fmt.Errorf("backfill runs log_bytes: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT OR REPLACE INTO schema_migrations (version, applied_at) VALUES (2, ?)
		`, time.Now().UTC()); err != nil {
			return fmt.Errorf("record schema migration 2: %w", err)
		}
	}

	if err := migrateRunnerEvents(ctx, tx); err != nil {
		return err
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration tx: %w", err)
	}

	return nil
}

func (s *SQLiteStore) ensureColumnTx(ctx context.Context, tx *sql.Tx, table, column, colDef string) error {
	found, err := func() (bool, error) {
		rows, err := tx.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s);", table))
		if err != nil {
			return false, fmt.Errorf("inspect table_info(%s): %w", table, err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var cid int
			var name, colType string
			var notNull int
			var dflt sql.NullString
			var pk int
			if err := rows.Scan(&cid, &name, &colType, &notNull, &dflt, &pk); err != nil {
				return false, fmt.Errorf("scan table_info(%s): %w", table, err)
			}
			if name == column {
				return true, nil
			}
		}
		if err := rows.Err(); err != nil {
			return false, fmt.Errorf("iterate table_info(%s): %w", table, err)
		}
		return false, nil
	}()
	if err != nil {
		return err
	}
	if found {
		return nil
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s;", table, column, colDef)); err != nil {
		return fmt.Errorf("add column %s.%s: %w", table, column, err)
	}
	return nil
}

// Close closes the underlying SQLite database connection.
func (s *SQLiteStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// RecordRun inserts or updates the full run record and associated step records.
func (s *SQLiteStore) RecordRun(meta *monitor.RunMetadata) error {
	if meta == nil || meta.ID == "" {
		return errors.New("empty run metadata or ID")
	}
	for i, st := range meta.Steps {
		if st != nil && st.ID == "" {
			st.ID = fmt.Sprintf("step_%d", i+1)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := withQueryTimeout(context.Background())
	defer cancel()

	var endedAt sql.NullTime
	if !meta.EndedAt.IsZero() {
		endedAt = sql.NullTime{Time: meta.EndedAt, Valid: true}
	}

	stepCount := len(meta.Steps)

	var limitsJSON sql.NullString
	if meta.Limits != nil {
		b, err := json.Marshal(meta.Limits)
		if err != nil {
			return fmt.Errorf("marshal limits for run %s: %w", meta.ID, err)
		}
		limitsJSON = sql.NullString{String: string(b), Valid: true}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin record run tx %s: %w", meta.ID, err)
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO runs (
			id, repo_alias, repo_url, name, workflow, owner, repo, status,
			started_at, ended_at, duration_sec, driver, limits_json, peak_cpu_percent,
			peak_rss_bytes, total_net_rx_bytes, total_net_tx_bytes,
			total_disk_write_bytes, step_count
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			repo_alias = excluded.repo_alias,
			repo_url = excluded.repo_url,
			name = excluded.name,
			workflow = excluded.workflow,
			owner = excluded.owner,
			repo = excluded.repo,
			status = excluded.status,
			started_at = excluded.started_at,
			ended_at = excluded.ended_at,
			duration_sec = excluded.duration_sec,
			driver = excluded.driver,
			limits_json = excluded.limits_json,
			peak_cpu_percent = excluded.peak_cpu_percent,
			peak_rss_bytes = excluded.peak_rss_bytes,
			total_net_rx_bytes = excluded.total_net_rx_bytes,
			total_net_tx_bytes = excluded.total_net_tx_bytes,
			total_disk_write_bytes = excluded.total_disk_write_bytes,
			step_count = excluded.step_count
	`,
		meta.ID, meta.RepoAlias, meta.RepoURL, meta.Name, meta.Workflow, meta.Owner, meta.Repo, meta.Status,
		meta.StartedAt, endedAt, meta.DurationSec, meta.Driver, limitsJSON, meta.MetricsSummary.PeakCPUPercent,
		meta.MetricsSummary.PeakRSSBytes, meta.MetricsSummary.TotalNetRxBytes, meta.MetricsSummary.TotalNetTxBytes,
		meta.MetricsSummary.TotalDiskWrittenBytes, stepCount,
	)
	if err != nil {
		return fmt.Errorf("upsert run %s: %w", meta.ID, err)
	}

	for i, st := range meta.Steps {
		if st == nil {
			continue
		}
		var stStartedAt, stEndedAt sql.NullTime
		if !st.StartedAt.IsZero() {
			stStartedAt = sql.NullTime{Time: st.StartedAt, Valid: true}
		}
		if !st.EndedAt.IsZero() {
			stEndedAt = sql.NullTime{Time: st.EndedAt, Valid: true}
		}
		stepIndex := st.Number
		if stepIndex == 0 {
			stepIndex = i + 1
		}

		_, err := tx.ExecContext(ctx, `
			INSERT INTO steps (
				id, run_id, step_index, name, status, started_at, ended_at, duration_sec, exit_code
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(run_id, id) DO UPDATE SET
				step_index = excluded.step_index,
				name = excluded.name,
				status = excluded.status,
				started_at = excluded.started_at,
				ended_at = excluded.ended_at,
				duration_sec = excluded.duration_sec,
				exit_code = excluded.exit_code
		`,
			st.ID, meta.ID, stepIndex, st.Name, st.Status, stStartedAt, stEndedAt, st.DurationSec, st.ExitCode,
		)
		if err != nil {
			return fmt.Errorf("upsert step %s for run %s: %w", st.ID, meta.ID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit run %s: %w", meta.ID, err)
	}
	return nil
}

// UpdateRun updates an existing run metadata record and steps.
func (s *SQLiteStore) UpdateRun(meta *monitor.RunMetadata) error {
	return s.RecordRun(meta)
}

// GetRun reads and returns the full RunMetadata and StepMetadata for the given jobID.
func (s *SQLiteStore) GetRun(jobID string) (*monitor.RunMetadata, error) {
	return s.GetRunContext(context.Background(), jobID)
}

// GetRunContext reads and returns the full RunMetadata and StepMetadata for the given jobID,
// honoring caller context cancellation with a 15-second query timeout.
func (s *SQLiteStore) GetRunContext(ctx context.Context, jobID string) (*monitor.RunMetadata, error) {
	if jobID == "" {
		return nil, errors.New("empty job ID")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var (
		meta       monitor.RunMetadata
		endedAt    sql.NullTime
		limitsJSON sql.NullString
		peakCPU    float64
		peakRSS    uint64
		netRx      uint64
		netTx      uint64
		diskWrite  uint64
	)

	err := s.db.QueryRowContext(ctx, `
		SELECT id, repo_alias, repo_url, name, workflow, owner, repo, status,
		       started_at, ended_at, duration_sec, driver, limits_json, peak_cpu_percent,
		       peak_rss_bytes, total_net_rx_bytes, total_net_tx_bytes, total_disk_write_bytes
		FROM runs
		WHERE id = ?
	`, jobID).Scan(
		&meta.ID,
		&meta.RepoAlias,
		&meta.RepoURL,
		&meta.Name,
		&meta.Workflow,
		&meta.Owner,
		&meta.Repo,
		&meta.Status,
		&meta.StartedAt,
		&endedAt,
		&meta.DurationSec,
		&meta.Driver,
		&limitsJSON,
		&peakCPU,
		&peakRSS,
		&netRx,
		&netTx,
		&diskWrite,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrRunNotFound
		}
		return nil, fmt.Errorf("query run %s: %w", jobID, err)
	}

	if endedAt.Valid {
		meta.EndedAt = endedAt.Time
	}

	if limitsJSON.Valid && limitsJSON.String != "" {
		var lim config.LimitsConfig
		if err := json.Unmarshal([]byte(limitsJSON.String), &lim); err == nil {
			meta.Limits = &lim
		}
	}

	meta.MetricsSummary = monitor.RunMetricsSummary{
		PeakCPUPercent:        peakCPU,
		PeakRSSBytes:          peakRSS,
		TotalNetRxBytes:       netRx,
		TotalNetTxBytes:       netTx,
		TotalDiskWrittenBytes: diskWrite,
	}

	// Fetch steps with maintained log stats (single query, no N+1).
	stepRows, err := s.db.QueryContext(ctx, `
		SELECT id, step_index, name, status, started_at, ended_at, duration_sec, exit_code, log_lines, log_bytes
		FROM steps
		WHERE run_id = ?
		ORDER BY step_index ASC, started_at ASC
	`, jobID)
	if err != nil {
		return nil, fmt.Errorf("query steps for run %s: %w", jobID, err)
	}
	defer func() { _ = stepRows.Close() }()

	steps := make([]*monitor.StepMetadata, 0)
	for stepRows.Next() {
		var (
			st          monitor.StepMetadata
			stStartedAt sql.NullTime
			stEndedAt   sql.NullTime
		)
		if err := stepRows.Scan(&st.ID, &st.Number, &st.Name, &st.Status, &stStartedAt, &stEndedAt, &st.DurationSec, &st.ExitCode, &st.LogLines, &st.LogBytes); err != nil {
			return nil, fmt.Errorf("scan step: %w", err)
		}
		if stStartedAt.Valid {
			st.StartedAt = stStartedAt.Time
		}
		if stEndedAt.Valid {
			st.EndedAt = stEndedAt.Time
		}
		steps = append(steps, &st)
	}
	if err := stepRows.Err(); err != nil {
		return nil, fmt.Errorf("iterate steps for run %s: %w", jobID, err)
	}

	meta.Steps = steps
	return &meta, nil
}

// ListRuns returns run summaries sorted descending by started_at.
// If limit <= 0, all recorded runs are returned.
func (s *SQLiteStore) ListRuns(limit int) ([]*monitor.RunSummary, error) {
	return s.ListRunsContext(context.Background(), limit)
}

// ListRunsContext returns run summaries sorted descending by started_at,
// honoring caller context cancellation with a 15-second query timeout.
// If limit <= 0, all recorded runs are returned.
func (s *SQLiteStore) ListRunsContext(ctx context.Context, limit int) ([]*monitor.RunSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := withQueryTimeout(ctx)
	defer cancel()
	query := `
		SELECT id, repo_alias, repo_url, name, workflow, owner, repo, status,
		       started_at, ended_at, duration_sec, driver, peak_cpu_percent,
		       peak_rss_bytes, step_count
		FROM runs
		ORDER BY started_at DESC
	`
	var args []any
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	runs := make([]*monitor.RunSummary, 0)
	for rows.Next() {
		var (
			summary monitor.RunSummary
			endedAt sql.NullTime
		)
		if err := rows.Scan(
			&summary.ID,
			&summary.RepoAlias,
			&summary.RepoURL,
			&summary.Name,
			&summary.Workflow,
			&summary.Owner,
			&summary.Repo,
			&summary.Status,
			&summary.StartedAt,
			&endedAt,
			&summary.DurationSec,
			&summary.Driver,
			&summary.PeakCPUPercent,
			&summary.PeakRSSBytes,
			&summary.StepCount,
		); err != nil {
			return nil, fmt.Errorf("scan run summary: %w", err)
		}
		if endedAt.Valid {
			summary.EndedAt = endedAt.Time
		}
		runs = append(runs, &summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate run summaries: %w", err)
	}

	return runs, nil
}

func escapeSQLLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// toLowerASCII folds only ASCII A-Z to match SQLite's built-in ASCII-only LOWER().
func toLowerASCII(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		b.WriteByte(c)
	}
	return b.String()
}

// QueryRuns filters, counts, and paginates run summaries entirely in SQL without calling GetRun.
// When limit <= 0, all matching rows starting at offset are returned. Negative offset is treated as 0.
func (s *SQLiteStore) QueryRuns(limit, offset int, repo, status string, q ...string) ([]*monitor.RunSummary, int, error) {
	return s.QueryRunsContext(context.Background(), limit, offset, repo, status, q...)
}

// QueryRunsContext filters, counts, and paginates run summaries entirely in SQL without calling GetRun,
// honoring caller context cancellation with a 15-second query timeout.
// When limit <= 0, all matching rows starting at offset are returned. Negative offset is treated as 0.
func (s *SQLiteStore) QueryRunsContext(ctx context.Context, limit, offset int, repo, status string, q ...string) ([]*monitor.RunSummary, int, error) {
	var search string
	if len(q) > 0 {
		search = q[0]
	}
	return s.QueryRunsEndedSinceContext(ctx, limit, offset, repo, status, search, time.Time{})
}

// QueryRunsEndedSinceContext also filters by the inclusive end time when endedSince is set.
func (s *SQLiteStore) QueryRunsEndedSinceContext(ctx context.Context, limit, offset int, repo, status, q string, endedSince time.Time) ([]*monitor.RunSummary, int, error) {
	if offset < 0 {
		offset = 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := withQueryTimeout(ctx)
	defer cancel()

	whereClause, filterArgs := runFiltersSQL(repo, status, q, endedSince)

	var total int
	countQuery := "SELECT COUNT(*) FROM runs" + whereClause
	if err := s.db.QueryRowContext(ctx, countQuery, filterArgs...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count runs: %w", err)
	}

	query := `
		SELECT id, repo_alias, repo_url, name, workflow, owner, repo, status,
		       started_at, ended_at, duration_sec, driver, peak_cpu_percent,
		       peak_rss_bytes, step_count
		FROM runs` + whereClause + `
		ORDER BY started_at DESC`

	queryArgs := append([]any(nil), filterArgs...)
	if limit > 0 {
		query += " LIMIT ? OFFSET ?"
		queryArgs = append(queryArgs, limit, offset)
	} else if offset > 0 {
		query += " LIMIT -1 OFFSET ?"
		queryArgs = append(queryArgs, offset)
	}

	rows, err := s.db.QueryContext(ctx, query, queryArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("query runs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	runs, err := scanQueriedRuns(rows)
	if err != nil {
		return nil, 0, err
	}
	return runs, total, nil
}

func scanQueriedRuns(rows *sql.Rows) ([]*monitor.RunSummary, error) {
	runs := make([]*monitor.RunSummary, 0)
	for rows.Next() {
		var (
			summary monitor.RunSummary
			endedAt sql.NullTime
		)
		if err := rows.Scan(
			&summary.ID,
			&summary.RepoAlias,
			&summary.RepoURL,
			&summary.Name,
			&summary.Workflow,
			&summary.Owner,
			&summary.Repo,
			&summary.Status,
			&summary.StartedAt,
			&endedAt,
			&summary.DurationSec,
			&summary.Driver,
			&summary.PeakCPUPercent,
			&summary.PeakRSSBytes,
			&summary.StepCount,
		); err != nil {
			return nil, fmt.Errorf("scan run summary: %w", err)
		}
		if endedAt.Valid {
			summary.EndedAt = endedAt.Time
		}
		runs = append(runs, &summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate queried run summaries: %w", err)
	}

	return runs, nil
}

func runFiltersSQL(repo, status, q string, endedSince time.Time) (string, []any) {
	var conditions []string
	var filterArgs []any
	if repo != "" {
		conditions = append(conditions, "(repo = ? OR repo_alias = ?)")
		filterArgs = append(filterArgs, repo, repo)
	}
	if status != "" {
		if strings.EqualFold(status, "cancelled") || strings.EqualFold(status, "canceled") {
			conditions = append(conditions, "status IN (?, ?)")
			filterArgs = append(filterArgs, string(monitor.StatusCancelled), "canceled")
		} else {
			conditions = append(conditions, "status = ?")
			filterArgs = append(filterArgs, status)
		}
	}
	if q != "" {
		pattern := "%" + escapeSQLLike(toLowerASCII(q)) + "%"
		conditions = append(conditions, `(LOWER(workflow) LIKE ? ESCAPE '\' OR LOWER(name) LIKE ? ESCAPE '\' OR LOWER(id) LIKE ? ESCAPE '\')`)
		filterArgs = append(filterArgs, pattern, pattern, pattern)
	}
	if !endedSince.IsZero() {
		conditions = append(conditions, "actr_utc_datetime(ended_at) >= ?")
		filterArgs = append(filterArgs, endedSince.UTC().Format(sortableDateTime))
	}
	if len(conditions) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conditions, " AND "), filterArgs
}

// CountRunsByStatus returns counts of queued and running runs via a single grouped query.
func (s *SQLiteStore) CountRunsByStatus() (queued, running int, err error) {
	return s.CountRunsByStatusContext(context.Background())
}

// CountRunsByStatusContext returns counts of queued and running runs via a single grouped query,
// honoring caller context cancellation with a 15-second query timeout.
func (s *SQLiteStore) CountRunsByStatusContext(ctx context.Context) (queued, running int, err error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := withQueryTimeout(ctx)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, `
		SELECT status, COUNT(*)
		FROM runs
		WHERE status IN (?, ?)
		GROUP BY status
	`, monitor.StatusQueued, monitor.StatusRunning)
	if err != nil {
		return 0, 0, fmt.Errorf("count runs by status: %w", err)
	}
	defer func() { _ = rows.Close() }()

	for rows.Next() {
		var st string
		var cnt int
		if err := rows.Scan(&st, &cnt); err != nil {
			return 0, 0, fmt.Errorf("scan run status count: %w", err)
		}
		switch monitor.StepStatus(st) {
		case monitor.StatusQueued:
			queued = cnt
		case monitor.StatusRunning:
			running = cnt
		}
	}
	if err := rows.Err(); err != nil {
		return 0, 0, fmt.Errorf("iterate run status counts: %w", err)
	}
	return queued, running, nil
}

// AppendStepLogs appends a batch of log lines atomically within a single transaction.
func (s *SQLiteStore) AppendStepLogs(jobID, stepID string, lines []string) error {
	if jobID == "" || stepID == "" {
		return errors.New("empty jobID or stepID")
	}
	if len(lines) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := withQueryTimeout(context.Background())
	defer cancel()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin log batch tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Ensure run and step exist so foreign key doesn't fail if log is appended before run/step metadata
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO runs (id, status, started_at)
		VALUES (?, ?, ?)
		ON CONFLICT(id) DO NOTHING
	`, jobID, monitor.StatusRunning, time.Now().UTC()); err != nil {
		return fmt.Errorf("ensure run %s for logs: %w", jobID, err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO steps (id, run_id, step_index, name, status)
		VALUES (?, ?, 0, ?, ?)
		ON CONFLICT(run_id, id) DO NOTHING
	`, stepID, jobID, stepID, monitor.StatusRunning); err != nil {
		return fmt.Errorf("ensure step %s/%s for logs: %w", jobID, stepID, err)
	}

	var maxLine int
	err = tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(line_num), 0) FROM step_logs WHERE run_id = ? AND step_id = ?", jobID, stepID).Scan(&maxLine)
	if err != nil {
		return fmt.Errorf("query max line num: %w", err)
	}
	startLine := maxLine + 1

	stmt, err := tx.PrepareContext(ctx, "INSERT INTO step_logs (run_id, step_id, line_num, log_line) VALUES (?, ?, ?, ?)")
	if err != nil {
		return fmt.Errorf("prepare log insert: %w", err)
	}
	defer func() { _ = stmt.Close() }()

	var addedBytes int64
	for i, line := range lines {
		if _, err := stmt.ExecContext(ctx, jobID, stepID, startLine+i, line); err != nil {
			return fmt.Errorf("exec log insert line %d: %w", startLine+i, err)
		}
		addedBytes += int64(len(line)) + 1
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE steps
		SET log_lines = log_lines + ?, log_bytes = log_bytes + ?
		WHERE run_id = ? AND id = ?
	`, len(lines), addedBytes, jobID, stepID); err != nil {
		return fmt.Errorf("update step log stats %s/%s: %w", jobID, stepID, err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE runs
		SET log_bytes = log_bytes + ?
		WHERE id = ?
	`, addedBytes, jobID); err != nil {
		return fmt.Errorf("update run log_bytes %s: %w", jobID, err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit log batch tx: %w", err)
	}
	return nil
}

// GetStepLogs returns all lines recorded for the given step in ascending order.
func (s *SQLiteStore) GetStepLogs(jobID, stepID string) ([]string, error) {
	return s.GetStepLogsContext(context.Background(), jobID, stepID)
}

// GetStepLogsContext returns all lines recorded for the given step in ascending order,
// honoring caller context cancellation with a 15-second query timeout.
func (s *SQLiteStore) GetStepLogsContext(ctx context.Context, jobID, stepID string) ([]string, error) {
	return s.GetStepLogsTailContext(ctx, jobID, stepID, 0)
}

// GetStepLogsTail returns up to the last maxLines lines recorded for the given step in ascending order.
// When maxLines <= 0, all lines are returned.
func (s *SQLiteStore) GetStepLogsTail(jobID, stepID string, maxLines int) ([]string, error) {
	return s.GetStepLogsTailContext(context.Background(), jobID, stepID, maxLines)
}

// GetStepLogsTailContext returns up to the last maxLines lines recorded for the given step in ascending order,
// honoring caller context cancellation with a 15-second query timeout. When maxLines <= 0, all lines are returned.
func (s *SQLiteStore) GetStepLogsTailContext(ctx context.Context, jobID, stepID string, maxLines int) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var (
		rows *sql.Rows
		err  error
	)
	if maxLines > 0 {
		rows, err = s.db.QueryContext(ctx, `
			SELECT log_line FROM (
				SELECT line_num, log_line
				FROM step_logs
				WHERE run_id = ? AND step_id = ?
				ORDER BY line_num DESC
				LIMIT ?
			) sub
			ORDER BY line_num ASC
		`, jobID, stepID, maxLines)
	} else {
		rows, err = s.db.QueryContext(ctx, "SELECT log_line FROM step_logs WHERE run_id = ? AND step_id = ? ORDER BY line_num ASC", jobID, stepID)
	}
	if err != nil {
		return nil, fmt.Errorf("query step logs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	logs := make([]string, 0)
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, fmt.Errorf("scan step log: %w", err)
		}
		logs = append(logs, line)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate step logs: %w", err)
	}

	return logs, nil
}

// GetStepLogsRange returns a bounded slice of step log lines starting at offset (0-indexed)
// along with the total line count for that step. When limit <= 0, all remaining lines are returned.
func (s *SQLiteStore) GetStepLogsRange(jobID, stepID string, offset, limit int) ([]string, int, error) {
	return s.GetStepLogsRangeContext(context.Background(), jobID, stepID, offset, limit)
}

// GetStepLogsRangeContext returns a bounded slice of step log lines starting at offset (0-indexed)
// along with the total line count for that step, honoring caller context cancellation with a 15-second query timeout.
// When limit <= 0, all remaining lines are returned.
func (s *SQLiteStore) GetStepLogsRangeContext(ctx context.Context, jobID, stepID string, offset, limit int) ([]string, int, error) {
	if offset < 0 {
		offset = 0
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := withQueryTimeout(ctx)
	defer cancel()

	var total int
	if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM step_logs WHERE run_id = ? AND step_id = ?", jobID, stepID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count step logs: %w", err)
	}
	if total == 0 || offset >= total {
		return []string{}, total, nil
	}

	var (
		rows *sql.Rows
		err  error
	)
	if limit > 0 {
		rows, err = s.db.QueryContext(ctx, `
			SELECT log_line FROM step_logs
			WHERE run_id = ? AND step_id = ?
			ORDER BY line_num ASC
			LIMIT ? OFFSET ?
		`, jobID, stepID, limit, offset)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT log_line FROM step_logs
			WHERE run_id = ? AND step_id = ?
			ORDER BY line_num ASC
			LIMIT -1 OFFSET ?
		`, jobID, stepID, offset)
	}
	if err != nil {
		return nil, 0, fmt.Errorf("query step logs range: %w", err)
	}
	defer func() { _ = rows.Close() }()

	logs := make([]string, 0)
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return nil, 0, fmt.Errorf("scan step log range: %w", err)
		}
		logs = append(logs, line)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate step logs range: %w", err)
	}

	return logs, total, nil
}

// AppendStepLog appends a single log line (satisfies LogStore interface).
func (s *SQLiteStore) AppendStepLog(jobID, stepID, line string) error {
	return s.AppendStepLogs(jobID, stepID, []string{line})
}

type sqliteStepLogReader struct {
	store    *SQLiteStore
	jobID    string
	stepID   string
	lastLine int
	buf      bytes.Buffer
	eof      bool
	closed   bool
}

func (r *sqliteStepLogReader) Read(p []byte) (int, error) {
	if r.closed {
		return 0, io.EOF
	}
	for r.buf.Len() == 0 {
		if r.eof {
			return 0, io.EOF
		}
		const batchSize = 512
		r.store.mu.RLock()
		ctx, cancel := withQueryTimeout(context.Background())
		rows, err := r.store.db.QueryContext(ctx, `
			SELECT line_num, log_line
			FROM step_logs
			WHERE run_id = ? AND step_id = ? AND line_num > ?
			ORDER BY line_num ASC
			LIMIT ?
		`, r.jobID, r.stepID, r.lastLine, batchSize)
		if err != nil {
			cancel()
			r.store.mu.RUnlock()
			return 0, fmt.Errorf("stream step logs: %w", err)
		}
		count, fetchErr := func() (int, error) {
			defer r.store.mu.RUnlock()
			defer cancel()
			defer func() { _ = rows.Close() }()
			n := 0
			for rows.Next() {
				var lineNum int
				var line string
				if err := rows.Scan(&lineNum, &line); err != nil {
					return 0, fmt.Errorf("scan streamed step log: %w", err)
				}
				r.lastLine = lineNum
				r.buf.WriteString(line)
				r.buf.WriteByte('\n')
				n++
			}
			if err := rows.Err(); err != nil {
				return 0, fmt.Errorf("iterate streamed step logs: %w", err)
			}
			return n, nil
		}()
		if fetchErr != nil {
			return 0, fetchErr
		}
		if count < batchSize {
			r.eof = true
		}
		if count == 0 {
			return 0, io.EOF
		}
	}
	return r.buf.Read(p)
}

func (r *sqliteStepLogReader) Close() error {
	r.closed = true
	r.buf.Reset()
	return nil
}

// GetStepLogReader returns a streaming reader for the step logs (satisfies LogStore interface).
// Rows are fetched incrementally in bounded batches so large logs do not buffer completely in memory.
func (s *SQLiteStore) GetStepLogReader(jobID, stepID string) (io.ReadCloser, error) {
	return &sqliteStepLogReader{
		store:  s,
		jobID:  jobID,
		stepID: stepID,
	}, nil
}

// StartRun initializes a run from job and limits (satisfies HistoryStore interface).
func (s *SQLiteStore) StartRun(job *monitor.JobInfo, limits *config.LimitsConfig, driver string) error {
	if job == nil || job.ID == "" {
		return errors.New("invalid job or empty job ID")
	}

	status := job.Status
	if status == "" {
		status = monitor.StatusRunning
	}

	startedAt := job.StartedAt
	if startedAt.IsZero() {
		startedAt = time.Now().UTC()
	}

	steps := make([]*monitor.StepMetadata, 0, len(job.Steps))
	for i, st := range job.Steps {
		if st == nil {
			continue
		}
		num := st.Number
		if num == 0 {
			num = i + 1
		}
		var stepDur int64
		if !st.EndedAt.IsZero() && !st.StartedAt.IsZero() {
			stepDur = int64(st.EndedAt.Sub(st.StartedAt).Seconds())
			if stepDur < 0 {
				stepDur = 0
			}
		}
		stepID := st.ID
		if stepID == "" {
			stepID = fmt.Sprintf("step_%d", i+1)
		}
		steps = append(steps, &monitor.StepMetadata{
			ID:          stepID,
			Number:      num,
			Name:        st.Name,
			Status:      st.Status,
			StartedAt:   st.StartedAt,
			EndedAt:     st.EndedAt,
			DurationSec: stepDur,
		})
	}

	var runDur int64
	if !job.EndedAt.IsZero() && !startedAt.IsZero() {
		runDur = int64(job.EndedAt.Sub(startedAt).Seconds())
		if runDur < 0 {
			runDur = 0
		}
	}

	meta := &monitor.RunMetadata{
		ID:          job.ID,
		Name:        job.Name,
		Workflow:    job.Workflow,
		Repo:        job.Repo,
		RepoAlias:   job.RepoAlias,
		RepoURL:     job.RepoURL,
		Owner:       job.Owner,
		Status:      status,
		StartedAt:   startedAt,
		EndedAt:     job.EndedAt,
		DurationSec: runDur,
		Driver:      driver,
		Limits:      limits,
		Steps:       steps,
	}

	return s.RecordRun(meta)
}

// FinishStep finalizes an individual step record (satisfies HistoryStore interface).
func (s *SQLiteStore) FinishStep(jobID, stepID, conclusion string, exitCode int, finishedAt time.Time, startedAt ...time.Time) error {
	if jobID == "" || stepID == "" {
		return errors.New("empty jobID or stepID")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := withQueryTimeout(context.Background())
	defer cancel()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin finish step tx %s/%s: %w", jobID, stepID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var sAt time.Time
	if len(startedAt) > 0 && !startedAt[0].IsZero() {
		sAt = startedAt[0]
	} else {
		var nullSAt sql.NullTime
		err := tx.QueryRowContext(ctx, "SELECT started_at FROM steps WHERE run_id = ? AND id = ?", jobID, stepID).Scan(&nullSAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("query step started_at %s/%s: %w", jobID, stepID, err)
		}
		if nullSAt.Valid {
			sAt = nullSAt.Time
		}
	}

	var dur int64
	if !sAt.IsZero() && !finishedAt.IsZero() {
		dur = int64(finishedAt.Sub(sAt).Seconds())
		if dur < 0 {
			dur = 0
		}
	}

	var sAtParam sql.NullTime
	if !sAt.IsZero() {
		sAtParam = sql.NullTime{Time: sAt, Valid: true}
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE steps
		SET status = ?, ended_at = ?, duration_sec = ?, exit_code = ?, started_at = COALESCE(started_at, ?)
		WHERE run_id = ? AND id = ?
	`, conclusion, finishedAt, dur, exitCode, sAtParam, jobID, stepID)
	if err != nil {
		return fmt.Errorf("finish step %s/%s: %w", jobID, stepID, err)
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("finish step rows affected %s/%s: %w", jobID, stepID, err)
	}
	if rows == 0 {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO steps (id, run_id, step_index, name, status, started_at, ended_at, duration_sec, exit_code)
			VALUES (?, ?, 0, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(run_id, id) DO UPDATE SET
				status = excluded.status,
				ended_at = excluded.ended_at,
				duration_sec = excluded.duration_sec,
				exit_code = excluded.exit_code,
				started_at = COALESCE(steps.started_at, excluded.started_at)
		`, stepID, jobID, stepID, conclusion, sAtParam, finishedAt, dur, exitCode)
		if err != nil {
			return fmt.Errorf("upsert finished step %s/%s: %w", jobID, stepID, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit finish step %s/%s: %w", jobID, stepID, err)
	}
	return nil
}

// FinishRun finalizes a run record with terminal status and metrics (satisfies HistoryStore interface).
func (s *SQLiteStore) FinishRun(jobID string, status monitor.StepStatus, metrics *monitor.RunMetricsSummary) error {
	if jobID == "" {
		return errors.New("empty jobID")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := withQueryTimeout(context.Background())
	defer cancel()
	now := time.Now().UTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin finish run tx %s: %w", jobID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var sAt, eAt time.Time
	var nullSAt, nullEAt sql.NullTime
	err = tx.QueryRowContext(ctx, "SELECT started_at, ended_at FROM runs WHERE id = ?", jobID).Scan(&nullSAt, &nullEAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("query run timestamps %s: %w", jobID, err)
	}
	if nullSAt.Valid {
		sAt = nullSAt.Time
	}
	if nullEAt.Valid && !nullEAt.Time.IsZero() {
		eAt = nullEAt.Time
	} else {
		eAt = now
	}

	var dur int64
	if !sAt.IsZero() {
		dur = int64(eAt.Sub(sAt).Seconds())
		if dur < 0 {
			dur = 0
		}
	}

	var peakCPU float64
	var peakRSS, netRx, netTx, diskWrite uint64
	if metrics != nil {
		peakCPU = metrics.PeakCPUPercent
		peakRSS = metrics.PeakRSSBytes
		netRx = metrics.TotalNetRxBytes
		netTx = metrics.TotalNetTxBytes
		diskWrite = metrics.TotalDiskWrittenBytes
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE runs
		SET status = ?, ended_at = ?, duration_sec = ?, peak_cpu_percent = ?, peak_rss_bytes = ?,
		    total_net_rx_bytes = ?, total_net_tx_bytes = ?, total_disk_write_bytes = ?
		WHERE id = ?
	`, status, eAt, dur, peakCPU, peakRSS, netRx, netTx, diskWrite, jobID)
	if err != nil {
		return fmt.Errorf("finish run %s: %w", jobID, err)
	}

	if status == monitor.StatusSuccess {
		if _, err := tx.ExecContext(ctx, `
			UPDATE steps
			SET status = ?
			WHERE run_id = ? AND status IN (?, ?, '')
		`, monitor.StatusSuccess, jobID, monitor.StatusRunning, monitor.StatusQueued); err != nil {
			return fmt.Errorf("finish steps for run %s: %w", jobID, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit finish run %s: %w", jobID, err)
	}
	return nil
}

// RecoverInterruptedRuns recovers runs interrupted mid-flight (satisfies Pruner interface).
func (s *SQLiteStore) RecoverInterruptedRuns() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := withQueryTimeout(context.Background())
	defer cancel()
	now := time.Now().UTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin recover interrupted runs tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	type runItem struct {
		id        string
		startedAt time.Time
	}
	interrupted, err := func() ([]runItem, error) {
		rows, err := tx.QueryContext(ctx, "SELECT id, started_at FROM runs WHERE status IN (?, ?)", monitor.StatusRunning, monitor.StatusQueued)
		if err != nil {
			return nil, fmt.Errorf("query interrupted runs: %w", err)
		}
		defer func() { _ = rows.Close() }()

		var items []runItem
		for rows.Next() {
			var item runItem
			var sAt sql.NullTime
			if err := rows.Scan(&item.id, &sAt); err != nil {
				return nil, fmt.Errorf("scan interrupted run: %w", err)
			}
			if sAt.Valid {
				item.startedAt = sAt.Time
			}
			items = append(items, item)
		}
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("iterate interrupted runs: %w", err)
		}
		return items, nil
	}()
	if err != nil {
		return 0, err
	}

	type stepItem struct {
		id        string
		startedAt time.Time
	}

	for _, item := range interrupted {
		var dur int64
		if !item.startedAt.IsZero() {
			dur = int64(now.Sub(item.startedAt).Seconds())
			if dur < 0 {
				dur = 0
			}
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE runs
			SET status = ?, ended_at = ?, duration_sec = ?
			WHERE id = ?
		`, StatusInterrupted, now, dur, item.id); err != nil {
			return 0, fmt.Errorf("update interrupted run %s: %w", item.id, err)
		}

		stepsToUpdate, err := func() ([]stepItem, error) {
			stepRows, err := tx.QueryContext(ctx, `
				SELECT id, started_at
				FROM steps
				WHERE run_id = ? AND (status IN (?, ?) OR status = '')
			`, item.id, monitor.StatusRunning, monitor.StatusQueued)
			if err != nil {
				return nil, fmt.Errorf("query interrupted steps for run %s: %w", item.id, err)
			}
			defer func() { _ = stepRows.Close() }()

			var items []stepItem
			for stepRows.Next() {
				var si stepItem
				var sNull sql.NullTime
				if err := stepRows.Scan(&si.id, &sNull); err != nil {
					return nil, fmt.Errorf("scan interrupted step for run %s: %w", item.id, err)
				}
				if sNull.Valid {
					si.startedAt = sNull.Time
				}
				items = append(items, si)
			}
			if err := stepRows.Err(); err != nil {
				return nil, fmt.Errorf("iterate interrupted steps for run %s: %w", item.id, err)
			}
			return items, nil
		}()
		if err != nil {
			return 0, err
		}

		for _, si := range stepsToUpdate {
			var sDur int64
			if !si.startedAt.IsZero() {
				sDur = int64(now.Sub(si.startedAt).Seconds())
				if sDur < 0 {
					sDur = 0
				}
			}
			if _, err := tx.ExecContext(ctx, `
				UPDATE steps
				SET status = ?, ended_at = ?, duration_sec = ?
				WHERE run_id = ? AND id = ?
			`, StatusInterrupted, now, sDur, item.id, si.id); err != nil {
				return 0, fmt.Errorf("update interrupted step %s/%s: %w", item.id, si.id, err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit interrupted runs recovery: %w", err)
	}
	return len(interrupted), nil
}

// Prune removes oldest completed runs keeping only maxRuns and enforcing maxDiskBytes (satisfies Pruner interface).
// Active runs (running, queued) are never pruned.
func (s *SQLiteStore) Prune(maxRuns int, maxDiskBytes ...int64) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := withQueryTimeout(context.Background())
	defer cancel()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin prune tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	prunedCount := 0

	// 1. Count pruning: remove oldest completed runs beyond maxRuns limit
	if maxRuns > 0 {
		res, err := tx.ExecContext(ctx, `
			DELETE FROM runs
			WHERE id IN (
				SELECT id FROM runs
				WHERE status NOT IN ('running', 'queued') AND ended_at IS NOT NULL
				ORDER BY started_at DESC
				LIMIT -1 OFFSET ?
			)
		`, maxRuns)
		if err != nil {
			return 0, fmt.Errorf("prune runs by count: %w", err)
		}
		rows, err := res.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("prune runs rows affected: %w", err)
		}
		prunedCount += int(rows)
	}

	// 2. Disk size retention: prune oldest completed runs until total tracked log bytes <= maxDiskBytes[0]
	if len(maxDiskBytes) > 0 && maxDiskBytes[0] > 0 {
		diskLimit := maxDiskBytes[0]
		var totalBytes int64
		err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(log_bytes), 0) FROM runs`).Scan(&totalBytes)
		if err != nil {
			return 0, fmt.Errorf("query total run log bytes: %w", err)
		}
		for totalBytes > diskLimit {
			// Delete oldest completed run
			var oldestID string
			var runBytes int64
			err = tx.QueryRowContext(ctx, `
				SELECT id, log_bytes FROM runs
				WHERE status NOT IN ('running', 'queued') AND ended_at IS NOT NULL
				ORDER BY started_at ASC
				LIMIT 1
			`).Scan(&oldestID, &runBytes)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					break
				}
				return 0, fmt.Errorf("query oldest completed run for prune: %w", err)
			}

			if _, err := tx.ExecContext(ctx, "DELETE FROM runs WHERE id = ?", oldestID); err != nil {
				return 0, fmt.Errorf("delete pruned run %s: %w", oldestID, err)
			}
			totalBytes -= runBytes
			prunedCount++
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit prune tx: %w", err)
	}
	return prunedCount, nil
}
