package history

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/adrijshikhar/actr/internal/monitor"
)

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
	return s.GetRunTelemetryContext(context.Background(), runID, limit)
}

// GetRunTelemetryContext returns persisted telemetry samples for a run in chronological order,
// honoring caller context cancellation with a 15-second query timeout.
// When limit > 0, the most recent limit samples are returned in ascending timestamp order.
func (s *SQLiteStore) GetRunTelemetryContext(ctx context.Context, runID string, limit int) ([]*monitor.TelemetrySample, error) {
	if runID == "" {
		return nil, nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := withQueryTimeout(ctx)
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
	return s.GetRecentTelemetryContext(context.Background(), limit)
}

// GetRecentTelemetryContext returns the most recent host/runner telemetry samples in chronological order,
// honoring caller context cancellation with a 15-second query timeout.
func (s *SQLiteStore) GetRecentTelemetryContext(ctx context.Context, limit int) ([]*monitor.TelemetrySample, error) {
	if limit <= 0 {
		limit = 200
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	ctx, cancel := withQueryTimeout(ctx)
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

	ctx, cancel := withQueryTimeout(context.Background())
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
		// Look up the cutoff row matching (timestamp DESC, id DESC) ordering using the timestamp index.
		var cutoffID int64
		var cutoffTS time.Time
		err := s.db.QueryRowContext(ctx, `
			SELECT id, timestamp
			FROM telemetry_samples
			ORDER BY timestamp DESC, id DESC
			LIMIT 1 OFFSET ?
		`, maxRows-1).Scan(&cutoffID, &cutoffTS)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return total, fmt.Errorf("find telemetry prune cutoff: %w", err)
		}
		if err == nil {
			res, err := s.db.ExecContext(ctx, `
				DELETE FROM telemetry_samples
				WHERE timestamp < ? OR (timestamp = ? AND id < ?)
			`, cutoffTS, cutoffTS, cutoffID)
			if err != nil {
				return total, fmt.Errorf("prune telemetry by count: %w", err)
			}
			if n, err := res.RowsAffected(); err == nil {
				total += int(n)
			}
		}
	}
	return total, nil
}
