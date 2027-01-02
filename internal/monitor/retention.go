package monitor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

// ErrNoDaemon means that nothing listens on the daemon socket.
var ErrNoDaemon = errors.New("no daemon is running")

// RetentionLimits is the body of POST /retention.
type RetentionLimits struct {
	MaxRuns          int   `json:"max_runs"`
	MaxDiskBytes     int64 `json:"max_disk_bytes"`
	MaxTelemetryDays int   `json:"max_telemetry_days"`
}

// handleRetention only sets the limits. Unlike /reload it reads no file and stops no job.
func (s *Server) handleRetention(w http.ResponseWriter, r *http.Request) {
	var limits RetentionLimits
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&limits); err != nil ||
		limits.MaxRuns <= 0 || limits.MaxDiskBytes <= 0 || limits.MaxTelemetryDays <= 0 {
		http.Error(w, "invalid limits", http.StatusBadRequest)
		return
	}
	s.mu.RLock()
	maxRows := s.maxTelemetryRows
	s.mu.RUnlock()
	s.WithRetention(limits.MaxRuns, limits.MaxDiskBytes)
	s.WithTelemetryRetention(maxRows, time.Duration(limits.MaxTelemetryDays)*24*time.Hour)
	w.WriteHeader(http.StatusOK)
}

// retentionLimits is read when a queued clean-up runs, not when it is queued.
func (s *Server) retentionLimits() (maxRuns int, maxDiskBytes int64, maxRows int, maxAge time.Duration) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	maxRuns, maxDiskBytes = s.maxRuns, s.maxDiskBytes
	if maxRuns <= 0 {
		maxRuns = 50
	}
	if maxDiskBytes <= 0 {
		maxDiskBytes = 200 * 1024 * 1024
	}
	return maxRuns, maxDiskBytes, s.maxTelemetryRows, s.maxTelemetryAge
}

// SetRetention gives a running daemon new history limits.
func (c *Client) SetRetention(ctx context.Context, limits RetentionLimits) error {
	body, err := json.Marshal(limits)
	if err != nil {
		return fmt.Errorf("encode retention limits: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://unix/retention", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create retention request: %w", err)
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		var op *net.OpError
		if errors.As(err, &op) && op.Op == "dial" && !op.Timeout() && !errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("%w: %w", ErrNoDaemon, err)
		}
		return fmt.Errorf("send retention request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("set retention: status %d", resp.StatusCode)
	}
	return nil
}
