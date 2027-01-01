package web

import (
	"context"
	"net/http"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/mem"
)

// StatusResponse represents the system status payload returned by GET /api/status.
type StatusResponse struct {
	Version           string  `json:"version"`
	DaemonConnected   bool    `json:"daemon_connected"`
	ActiveJobs        int     `json:"active_jobs"`
	QueuedJobs        int     `json:"queued_jobs"`
	TotalRunners      int     `json:"total_runners"`
	MaxConcurrentJobs int     `json:"max_concurrent_jobs,omitempty"`
	HostCPU           float64 `json:"host_cpu"`
	HostMemUsed       uint64  `json:"host_mem_used"`
	HostMemTotal      uint64  `json:"host_mem_total"`
	UptimeSeconds     int64   `json:"uptime_seconds"`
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

// handleStatus returns the current application, daemon, and host status in JSON.
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	resp := StatusResponse{
		Version:           s.cfg.Version,
		MaxConcurrentJobs: s.cfg.MaxConcurrentJobs,
	}

	if resp.Version == "" {
		resp.Version = "dev"
	}
	if resp.MaxConcurrentJobs <= 0 && s.cfg.ConfigDir != "" {
		resp.MaxConcurrentJobs = resolveMaxConcurrentJobsFromDir(s.cfg.ConfigDir)
	}

	// Query daemon controller if available
	if s.cfg.DaemonController != nil {
		if status, err := s.cfg.DaemonController.Status(); err == nil {
			if status == "running" || status == "active" {
				resp.DaemonConnected = true
			}
		}
	}

	// If daemon controller is not reporting active (e.g. CLI runner or manual daemon run),
	// check if MetricsProvider (daemon socket) is reachable with a short bounded timeout.
	if !resp.DaemonConnected && s.cfg.MetricsProvider != nil {
		checkCtx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
		if _, err := s.cfg.MetricsProvider.GetCurrentMetrics(checkCtx); err == nil {
			resp.DaemonConnected = true
		}
		cancel()
	}

	uptimeProv := s.resolveUptimeProvider()
	if !resp.DaemonConnected && s.cfg.DaemonController == nil && uptimeProv != nil {
		checkCtx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
		if up, err := uptimeProv.GetUptime(checkCtx); err == nil {
			resp.DaemonConnected = true
			if up > 0 {
				resp.UptimeSeconds = up
			}
		}
		cancel()
	} else if resp.DaemonConnected && uptimeProv != nil {
		checkCtx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
		if up, err := uptimeProv.GetUptime(checkCtx); err == nil && up > 0 {
			resp.UptimeSeconds = up
		}
		cancel()
	}

	// Query RunStore for active and queued job counts
	if s.cfg.RunStore != nil {
		if counter, ok := s.cfg.RunStore.(RunStatusCounter); ok && counter != nil {
			if queued, running, err := counter.CountRunsByStatus(r.Context()); err == nil {
				resp.QueuedJobs = queued
				resp.ActiveJobs = running
			} else {
				logger.Warn("web: failed to count runs by status", "error", err)
			}
		} else {
			if _, queuedTotal, err := s.cfg.RunStore.GetRuns(r.Context(), 1, 0, "", "queued", ""); err == nil {
				resp.QueuedJobs = queuedTotal
			}
			if _, activeTotal, err := s.cfg.RunStore.GetRuns(r.Context(), 1, 0, "", "running", ""); err == nil {
				resp.ActiveJobs = activeTotal
			}
		}
	}

	// Total runners & runner aggregation
	if s.cfg.RunnerProvider != nil {
		if rList, err := s.cfg.RunnerProvider.GetRunners(r.Context()); err == nil {
			resp.TotalRunners = len(rList)
			needQueued := resp.QueuedJobs == 0
			needActive := resp.ActiveJobs == 0
			for _, runInfo := range rList {
				if needQueued && runInfo.QueuedJobs > 0 {
					resp.QueuedJobs += runInfo.QueuedJobs
				}
				if needActive && runInfo.ActiveSlots > 0 {
					resp.ActiveJobs += runInfo.ActiveSlots
				}
			}
		}
	} else {
		resp.TotalRunners = len(s.fallbackRunners())
	}

	// Host telemetry with panic recovery for Darwin/unsupported environments
	func() {
		defer func() {
			_ = recover()
		}()

		if cpuPercents, err := cpu.Percent(0, false); err == nil && len(cpuPercents) > 0 {
			resp.HostCPU = cpuPercents[0]
		}
		if vMem, err := mem.VirtualMemory(); err == nil && vMem != nil {
			resp.HostMemTotal = vMem.Total
			resp.HostMemUsed = vMem.Used
		}
	}()

	writeJSON(w, http.StatusOK, resp)
}
