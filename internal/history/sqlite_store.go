package history

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/monitor"
	_ "modernc.org/sqlite"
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

// NewSQLiteStore initializes a pure-Go SQLite storage engine at dbPath.
// Parent directories are created automatically if they do not exist.
func NewSQLiteStore(dbPath string) (*SQLiteStore, error) {
	if dbPath == "" {
		return nil, errors.New("dbPath cannot be empty")
	}

	if err := os.MkdirAll(filepath.Dir(dbPath), 0700); err != nil {
		return nil, fmt.Errorf("failed to create sqlite directory %s: %w", filepath.Dir(dbPath), err)
	}

	u := url.URL{
		Scheme:   "file",
		Path:     filepath.ToSlash(dbPath),
		RawQuery: "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(ON)",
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
	`

	if _, err := s.db.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("exec schema ddl: %w", err)
	}

	// Backward-compatible schema migration if limits_json column is absent
	_, _ = s.db.ExecContext(ctx, "ALTER TABLE runs ADD COLUMN limits_json TEXT;")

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

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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
	if jobID == "" {
		return nil, errors.New("empty job ID")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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

	// Fetch steps
	stepRows, err := s.db.QueryContext(ctx, `
		SELECT id, step_index, name, status, started_at, ended_at, duration_sec, exit_code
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
		if err := stepRows.Scan(&st.ID, &st.Number, &st.Name, &st.Status, &stStartedAt, &stEndedAt, &st.DurationSec, &st.ExitCode); err != nil {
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

	// Compute log stats for each step
	for _, st := range steps {
		var lineCount int
		var byteCount int64
		err := s.db.QueryRowContext(ctx, `
			SELECT COUNT(*), COALESCE(SUM(LENGTH(CAST(log_line AS BLOB)) + 1), 0)
			FROM step_logs
			WHERE run_id = ? AND step_id = ?
		`, jobID, st.ID).Scan(&lineCount, &byteCount)
		if err != nil {
			return nil, fmt.Errorf("scan log stats for step %s: %w", st.ID, err)
		}
		st.LogLines = lineCount
		st.LogBytes = byteCount
	}

	meta.Steps = steps
	return &meta, nil
}

// ListRuns returns run summaries sorted descending by started_at.
// If limit <= 0, all recorded runs are returned.
func (s *SQLiteStore) ListRuns(limit int) ([]*monitor.RunSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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

	for i, line := range lines {
		if _, err := stmt.ExecContext(ctx, jobID, stepID, startLine+i, line); err != nil {
			return fmt.Errorf("exec log insert line %d: %w", startLine+i, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit log batch tx: %w", err)
	}
	return nil
}

// GetStepLogs returns all lines recorded for the given step in ascending order.
func (s *SQLiteStore) GetStepLogs(jobID, stepID string) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rows, err := s.db.QueryContext(ctx, "SELECT log_line FROM step_logs WHERE run_id = ? AND step_id = ? ORDER BY line_num ASC", jobID, stepID)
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

// AppendStepLog appends a single log line (satisfies LogStore interface).
func (s *SQLiteStore) AppendStepLog(jobID, stepID, line string) error {
	return s.AppendStepLogs(jobID, stepID, []string{line})
}

// GetStepLogReader returns a readable stream for the step logs (satisfies LogStore interface).
func (s *SQLiteStore) GetStepLogReader(jobID, stepID string) (io.ReadCloser, error) {
	lines, err := s.GetStepLogs(jobID, stepID)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	for _, l := range lines {
		buf.WriteString(l)
		buf.WriteByte('\n')
	}
	return io.NopCloser(&buf), nil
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

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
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

	// 2. Disk size retention: prune oldest completed runs until total log bytes <= maxDiskBytes[0]
	if len(maxDiskBytes) > 0 && maxDiskBytes[0] > 0 {
		diskLimit := maxDiskBytes[0]
		var totalBytes int64
		err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(SUM(LENGTH(CAST(log_line AS BLOB)) + 1), 0)
			FROM step_logs
		`).Scan(&totalBytes)
		if err != nil {
			return 0, fmt.Errorf("query total step log bytes: %w", err)
		}
		for totalBytes > diskLimit {
			// Delete oldest completed run
			var oldestID string
			err = tx.QueryRowContext(ctx, `
				SELECT id FROM runs
				WHERE status NOT IN ('running', 'queued') AND ended_at IS NOT NULL
				ORDER BY started_at ASC
				LIMIT 1
			`).Scan(&oldestID)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					break
				}
				return 0, fmt.Errorf("query oldest completed run for prune: %w", err)
			}

			var runBytes int64
			if err := tx.QueryRowContext(ctx, `
				SELECT COALESCE(SUM(LENGTH(CAST(log_line AS BLOB)) + 1), 0)
				FROM step_logs
				WHERE run_id = ?
			`, oldestID).Scan(&runBytes); err != nil {
				return 0, fmt.Errorf("query step log bytes for run %s: %w", oldestID, err)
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

func clampInt64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v) // #nosec G115 -- value is bounded by math.MaxInt64
}

// RecordTelemetrySample persists a single host/step/thermal telemetry sample into telemetry_samples.
func (s *SQLiteStore) RecordTelemetrySample(runID, repoAlias string, sample *monitor.TelemetrySample) error {
	if sample == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ts := sample.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	var battPct sql.NullInt64
	if sample.BatteryPercent != nil {
		battPct = sql.NullInt64{Int64: int64(*sample.BatteryPercent), Valid: true}
	}
	var battCharging sql.NullInt64
	if sample.BatteryCharging != nil {
		v := int64(0)
		if *sample.BatteryCharging {
			v = 1
		}
		battCharging = sql.NullInt64{Int64: v, Valid: true}
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO telemetry_samples (
			run_id, repo_alias, timestamp, pid, pgid, process_count, thread_count,
			step_name, step_elapsed_sec, step_cpu_percent, step_rss_bytes, step_working_set_bytes,
			cpu_throttled_sec, disk_used_bytes, disk_free_bytes, disk_total_bytes, disk_used_ratio,
			disk_write_rate, disk_read_rate, disk_written_bytes, disk_inodes_free,
			net_rx_rate, net_tx_rate, net_rx_bytes, net_tx_bytes,
			host_cpu_percent, host_mem_used, host_mem_total, host_load_1m,
			host_temp_celsius, thermal_zone, battery_percent, battery_temp_celsius, battery_charging,
			cpu_freq_mhz, cpu_freq_max_mhz, cpu_hw_max_mhz, cpu_throttle_ratio,
			cgroup_throttled_count, cgroup_throttled_sec, trace_id, span_id
		) VALUES (
			?, ?, ?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?,
			?, ?, ?, ?,
			?, ?, ?, ?,
			?, ?, ?, ?, ?,
			?, ?, ?, ?,
			?, ?, ?, ?
		)
	`,
		runID, repoAlias, ts.UTC(), sample.PID, sample.PGID, sample.ProcessCount, sample.ThreadCount,
		sample.ActiveStepName, sample.StepElapsedSec, sample.StepCPU, clampInt64(sample.StepRSSBytes), clampInt64(sample.StepWorkingSetBytes),
		sample.CPUThrottledSec, clampInt64(sample.DiskUsedBytes), clampInt64(sample.DiskFreeBytes), clampInt64(sample.DiskTotalBytes), sample.DiskUsedRatio,
		clampInt64(sample.DiskWriteRate), clampInt64(sample.StepDiskReadRate), clampInt64(sample.DiskWrittenBytes), clampInt64(sample.DiskInodesFree),
		clampInt64(sample.NetRxRate), clampInt64(sample.NetTxRate), clampInt64(sample.NetRxBytes), clampInt64(sample.NetTxBytes),
		sample.HostCPU, clampInt64(sample.HostMemUsed), clampInt64(sample.HostMemTotal), sample.HostLoad1m,
		sample.HostTempCelsius, sample.ThermalZone, battPct, sample.BatteryTempCelsius, battCharging,
		sample.CPUFreqMHz, sample.CPUFreqMaxMHz, sample.CPUHWMaxMHz, sample.CPUThrottleRatio,
		clampInt64(sample.CgroupThrottledCount), sample.CgroupThrottledSec, sample.TraceID, sample.SpanID,
	)
	if err != nil {
		return fmt.Errorf("insert telemetry sample: %w", err)
	}
	return nil
}

const telemetrySelectCols = `
	timestamp, pid, pgid, process_count, thread_count,
	step_name, step_elapsed_sec, step_cpu_percent, step_rss_bytes, step_working_set_bytes,
	cpu_throttled_sec, disk_used_bytes, disk_free_bytes, disk_total_bytes, disk_used_ratio,
	disk_write_rate, disk_read_rate, disk_written_bytes, disk_inodes_free,
	net_rx_rate, net_tx_rate, net_rx_bytes, net_tx_bytes,
	host_cpu_percent, host_mem_used, host_mem_total, host_load_1m,
	host_temp_celsius, thermal_zone, battery_percent, battery_temp_celsius, battery_charging,
	cpu_freq_mhz, cpu_freq_max_mhz, cpu_hw_max_mhz, cpu_throttle_ratio,
	cgroup_throttled_count, cgroup_throttled_sec, trace_id, span_id
`

func scanTelemetryRows(rows *sql.Rows) ([]*monitor.TelemetrySample, error) {
	var out []*monitor.TelemetrySample
	for rows.Next() {
		var (
			s                                                                                monitor.TelemetrySample
			stepRSS, stepWS, diskUsed, diskFree, diskTotal, diskWrite, diskRead, diskWritten int64
			diskInodes, netRxRate, netTxRate, netRx, netTx, hostMemUsed, hostMemTotal        int64
			cgThrottledCount                                                                 int64
			battPct, battCharging                                                            sql.NullInt64
		)
		if err := rows.Scan(
			&s.Timestamp, &s.PID, &s.PGID, &s.ProcessCount, &s.ThreadCount,
			&s.ActiveStepName, &s.StepElapsedSec, &s.StepCPU, &stepRSS, &stepWS,
			&s.CPUThrottledSec, &diskUsed, &diskFree, &diskTotal, &s.DiskUsedRatio,
			&diskWrite, &diskRead, &diskWritten, &diskInodes,
			&netRxRate, &netTxRate, &netRx, &netTx,
			&s.HostCPU, &hostMemUsed, &hostMemTotal, &s.HostLoad1m,
			&s.HostTempCelsius, &s.ThermalZone, &battPct, &s.BatteryTempCelsius, &battCharging,
			&s.CPUFreqMHz, &s.CPUFreqMaxMHz, &s.CPUHWMaxMHz, &s.CPUThrottleRatio,
			&cgThrottledCount, &s.CgroupThrottledSec, &s.TraceID, &s.SpanID,
		); err != nil {
			return nil, fmt.Errorf("scan telemetry sample: %w", err)
		}
		if stepRSS > 0 {
			s.StepRSSBytes = uint64(stepRSS)
		}
		if stepWS > 0 {
			s.StepWorkingSetBytes = uint64(stepWS)
		}
		if diskUsed > 0 {
			s.DiskUsedBytes = uint64(diskUsed)
		}
		if diskFree > 0 {
			s.DiskFreeBytes = uint64(diskFree)
		}
		if diskTotal > 0 {
			s.DiskTotalBytes = uint64(diskTotal)
		}
		if diskWrite > 0 {
			s.DiskWriteRate = uint64(diskWrite)
		}
		if diskRead > 0 {
			s.StepDiskReadRate = uint64(diskRead)
		}
		if diskWritten > 0 {
			s.DiskWrittenBytes = uint64(diskWritten)
		}
		if diskInodes > 0 {
			s.DiskInodesFree = uint64(diskInodes)
		}
		if netRxRate > 0 {
			s.NetRxRate = uint64(netRxRate)
		}
		if netTxRate > 0 {
			s.NetTxRate = uint64(netTxRate)
		}
		if netRx > 0 {
			s.NetRxBytes = uint64(netRx)
		}
		if netTx > 0 {
			s.NetTxBytes = uint64(netTx)
		}
		if hostMemUsed > 0 {
			s.HostMemUsed = uint64(hostMemUsed)
		}
		if hostMemTotal > 0 {
			s.HostMemTotal = uint64(hostMemTotal)
		}
		if cgThrottledCount > 0 {
			s.CgroupThrottledCount = uint64(cgThrottledCount)
		}
		if battPct.Valid {
			p := int(battPct.Int64)
			s.BatteryPercent = &p
		}
		if battCharging.Valid {
			c := battCharging.Int64 != 0
			s.BatteryCharging = &c
		}
		out = append(out, &s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate telemetry samples: %w", err)
	}
	return out, nil
}

// GetRunTelemetry returns persisted telemetry samples for a run in chronological order.
// When limit > 0, the most recent limit samples are returned in ascending timestamp order.
func (s *SQLiteStore) GetRunTelemetry(runID string, limit int) ([]*monitor.TelemetrySample, error) {
	if runID == "" {
		return nil, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var (
		rows *sql.Rows
		err  error
	)
	if limit > 0 {
		rows, err = s.db.QueryContext(ctx, `
			SELECT `+telemetrySelectCols+` FROM (
				SELECT id, `+telemetrySelectCols+`
				FROM telemetry_samples
				WHERE run_id = ?
				ORDER BY timestamp DESC, id DESC
				LIMIT ?
			) sub
			ORDER BY timestamp ASC, id ASC
		`, runID, limit)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT `+telemetrySelectCols+`
			FROM telemetry_samples
			WHERE run_id = ?
			ORDER BY timestamp ASC, id ASC
		`, runID)
	}
	if err != nil {
		return nil, fmt.Errorf("query run telemetry %s: %w", runID, err)
	}
	defer func() { _ = rows.Close() }()
	return scanTelemetryRows(rows)
}

// GetRecentTelemetry returns the most recent host/runner telemetry samples in chronological order.
func (s *SQLiteStore) GetRecentTelemetry(limit int) ([]*monitor.TelemetrySample, error) {
	if limit <= 0 {
		limit = 200
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, `
		SELECT `+telemetrySelectCols+` FROM (
			SELECT id, `+telemetrySelectCols+`
			FROM telemetry_samples
			ORDER BY timestamp DESC, id DESC
			LIMIT ?
		) sub
		ORDER BY timestamp ASC, id ASC
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("query recent telemetry: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanTelemetryRows(rows)
}

// PruneTelemetry deletes telemetry samples older than maxAge and trims total rows to maxRows.
func (s *SQLiteStore) PruneTelemetry(maxRows int, maxAge time.Duration) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	total := 0
	if maxAge > 0 {
		cutoff := time.Now().UTC().Add(-maxAge)
		res, err := s.db.ExecContext(ctx, `DELETE FROM telemetry_samples WHERE timestamp < ?`, cutoff)
		if err != nil {
			return 0, fmt.Errorf("prune telemetry by age: %w", err)
		}
		if n, err := res.RowsAffected(); err == nil {
			total += int(n)
		}
	}
	if maxRows > 0 {
		res, err := s.db.ExecContext(ctx, `
			DELETE FROM telemetry_samples
			WHERE id IN (
				SELECT id FROM telemetry_samples
				ORDER BY timestamp DESC, id DESC
				LIMIT -1 OFFSET ?
			)
		`, maxRows)
		if err != nil {
			return 0, fmt.Errorf("prune telemetry by count: %w", err)
		}
		if n, err := res.RowsAffected(); err == nil {
			total += int(n)
		}
	}
	return total, nil
}
