package web

import (
	"context"
	"net/http"
	"runtime"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
)

// StatusResponse represents the system status payload returned by GET /api/status.
type StatusResponse struct {
	Version           string   `json:"version"`
	DaemonConnected   bool     `json:"daemon_connected"`
	ActiveJobs        int      `json:"active_jobs"`
	QueuedJobs        int      `json:"queued_jobs"`
	TotalRunners      int      `json:"total_runners"`
	MaxConcurrentJobs int      `json:"max_concurrent_jobs,omitempty"`
	CPUCores          int      `json:"cpu_cores"`
	HostCPU           *float64 `json:"host_cpu"`
	HostMemUsed       uint64   `json:"host_mem_used"`
	HostMemTotal      uint64   `json:"host_mem_total"`
	UptimeSeconds     int64    `json:"uptime_seconds"`
}

func (s *Server) resolveUptimeProvider() UptimeProvider {
	if s.cfg.UptimeProvider != nil {
		return s.cfg.UptimeProvider
	}
	if up, ok := s.cfg.MetricsProvider.(UptimeProvider); ok && up != nil {
		return up
	}
	if up, ok := s.cfg.DaemonController.(UptimeProvider); ok && up != nil {
		return up
	}
	return nil
}

func (s *Server) resolveSnapshotProvider() SnapshotProvider {
	if sp, ok := s.cfg.UptimeProvider.(SnapshotProvider); ok && sp != nil {
		return sp
	}
	if s.cfg.UptimeProvider == nil {
		if sp, ok := s.cfg.MetricsProvider.(SnapshotProvider); ok && sp != nil {
			return sp
		}
	}
	return nil
}

// handleStatus returns the current application, daemon, and host status in JSON.
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	resp := StatusResponse{
		Version:           s.cfg.Version,
		MaxConcurrentJobs: s.cfg.MaxConcurrentJobs,
		CPUCores:          runtime.NumCPU(),
	}
	if resp.Version == "" {
		resp.Version = "dev"
	}

	snap := s.readDaemonStatus(r.Context(), &resp)
	if !s.cfg.DemoMode && snap.GlobalMaxJobs > 0 {
		resp.MaxConcurrentJobs = snap.GlobalMaxJobs
	} else if resp.MaxConcurrentJobs <= 0 && s.cfg.ConfigDir != "" {
		resp.MaxConcurrentJobs = ResolveMaxConcurrentJobs(s.cfg.ConfigDir)
	}
	s.readJobCounts(r.Context(), &resp)
	setStatusHostMetrics(&resp, snap.Metrics)
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) readDaemonStatus(ctx context.Context, resp *StatusResponse) DaemonSnapshot {
	var snap DaemonSnapshot
	if provider := s.resolveSnapshotProvider(); provider != nil {
		checkCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		result, err := provider.GetDaemonSnapshot(checkCtx)
		cancel()
		if err == nil && result != nil {
			snap = *result
			resp.DaemonConnected = true
		}
	} else {
		if s.cfg.MetricsProvider != nil {
			checkCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
			metrics, err := s.cfg.MetricsProvider.GetCurrentMetrics(checkCtx)
			cancel()
			if err == nil {
				resp.DaemonConnected = true
				snap.Metrics = metrics
			}
		}
		if provider := s.resolveUptimeProvider(); provider != nil {
			checkCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
			uptime, err := provider.GetUptime(checkCtx)
			cancel()
			if err == nil {
				resp.DaemonConnected = true
				snap.UptimeSeconds = uptime
			}
		}
	}
	if !resp.DaemonConnected && s.cfg.DaemonController != nil {
		status, err := s.cfg.DaemonController.Status()
		resp.DaemonConnected = err == nil && (status == "running" || status == "active")
	}
	resp.UptimeSeconds = snap.UptimeSeconds
	return snap
}

func (s *Server) readJobCounts(ctx context.Context, resp *StatusResponse) {
	var queuedKnown, activeKnown bool
	if counter, ok := s.cfg.RunStore.(RunStatusCounter); ok && counter != nil {
		if queued, active, err := counter.CountRunsByStatus(ctx); err == nil {
			resp.QueuedJobs, resp.ActiveJobs = queued, active
			queuedKnown, activeKnown = true, true
		} else {
			logger.Warn("web: failed to count runs by status", "error", err)
		}
	} else if s.cfg.RunStore != nil {
		_, queued, err := s.cfg.RunStore.GetRuns(ctx, 1, 0, "", "queued", "")
		if queuedKnown = err == nil; queuedKnown {
			resp.QueuedJobs = queued
		}
		_, active, err := s.cfg.RunStore.GetRuns(ctx, 1, 0, "", "running", "")
		if activeKnown = err == nil; activeKnown {
			resp.ActiveJobs = active
		}
	}
	if s.cfg.RunnerProvider == nil {
		resp.TotalRunners = len(s.fallbackRunners())
		return
	}
	runners, err := s.cfg.RunnerProvider.GetRunners(ctx)
	if err != nil {
		return
	}
	resp.TotalRunners = len(runners)
	for _, runner := range runners {
		if !queuedKnown {
			resp.QueuedJobs += runner.QueuedJobs
		}
		if !activeKnown {
			resp.ActiveJobs += runner.ActiveSlots
		}
	}
}

func setStatusHostMetrics(resp *StatusResponse, live *monitor.RunnerMetrics) {
	if live != nil {
		resp.HostCPU = &live.HostCPU
		if live.HostMemTotal > 0 {
			resp.HostMemTotal, resp.HostMemUsed = live.HostMemTotal, live.HostMemUsed
		}
		return
	}
	host := fallbackHostMetrics()
	resp.HostCPU = host.HostCPU
	if host.HostMemTotal != nil {
		resp.HostMemTotal, resp.HostMemUsed = *host.HostMemTotal, *host.HostMemUsed
	}
}
