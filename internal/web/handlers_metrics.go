package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
)

type hostMetrics struct {
	Timestamp    time.Time `json:"timestamp"`
	HostCPU      *float64  `json:"host_cpu,omitempty"`
	HostMemUsed  *uint64   `json:"host_mem_used,omitempty"`
	HostMemTotal *uint64   `json:"host_mem_total,omitempty"`
	HostLoad1m   *float64  `json:"host_load_1m,omitempty"`
}

var hostMetricsCache struct {
	sync.Mutex
	sample hostMetrics
}

func fallbackHostMetrics() *hostMetrics {
	hostMetricsCache.Lock()
	defer hostMetricsCache.Unlock()
	if time.Since(hostMetricsCache.sample.Timestamp) >= time.Second {
		hostMetricsCache.sample = readHostMetrics()
	}
	sample := hostMetricsCache.sample
	return &sample
}

func readHostMetrics() (metrics hostMetrics) {
	metrics.Timestamp = time.Now()
	defer func() { _ = recover() }()

	if percents, err := cpu.Percent(0, false); err == nil && len(percents) > 0 {
		metrics.HostCPU = &percents[0]
	}
	if vMem, err := mem.VirtualMemory(); err == nil && vMem != nil && vMem.Total > 0 {
		metrics.HostMemTotal = &vMem.Total
		metrics.HostMemUsed = &vMem.Used
	}
	if avg, err := load.Avg(); err == nil && avg != nil {
		metrics.HostLoad1m = &avg.Load1
	}
	return metrics
}

func (s *Server) getCurrentMetrics(ctx context.Context) any {
	if s.cfg.MetricsProvider != nil {
		metricsCtx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		if m, err := s.cfg.MetricsProvider.GetCurrentMetrics(metricsCtx); err == nil && m != nil {
			return m
		}
	}
	return fallbackHostMetrics()
}

// handleMetricsCurrent returns an instant snapshot of runner / host metrics in JSON.
func (s *Server) handleMetricsCurrent(w http.ResponseWriter, r *http.Request) {
	metrics := s.getCurrentMetrics(r.Context())
	writeJSON(w, http.StatusOK, metrics)
}

// handleMetricsStream streams live metrics snapshots every 1s via Server-Sent Events (SSE).
func (s *Server) handleMetricsStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	sendSample := func() bool {
		m := s.getCurrentMetrics(r.Context())
		data, err := json.Marshal(m)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "event: metrics\ndata: %s\n\n", data); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	// Send initial snapshot immediately
	if !sendSample() {
		return
	}

	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.stopCh:
			return
		case <-ticker.C:
			if !sendSample() {
				return
			}
		}
	}
}

// handleRunMetrics returns historical telemetry sample points for a completed or active run.
func (s *Server) handleRunMetrics(w http.ResponseWriter, r *http.Request) {
	if s.cfg.RunStore == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "run store not configured")
		return
	}

	id := r.PathValue("id")
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "missing run id")
		return
	}

	samples, err := s.cfg.RunStore.GetRunMetrics(r.Context(), id)
	if err != nil {
		logger.Error("web: failed to get run metrics", "run_id", id, "error", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to get run metrics")
		return
	}

	if samples == nil {
		samples = []*monitor.TelemetrySample{}
	}

	writeJSON(w, http.StatusOK, samples)
}

// handleMetricsHistory returns persisted telemetry samples across runs (or filtered by run_id).
func (s *Server) handleMetricsHistory(w http.ResponseWriter, r *http.Request) {
	thStore, ok := s.cfg.RunStore.(TelemetryHistoryStore)
	if !ok || thStore == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "telemetry history store not configured")
		return
	}

	limit := 500
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			writeJSONError(w, http.StatusBadRequest, "invalid limit parameter")
			return
		}
		if parsed > 10000 {
			parsed = 10000
		}
		limit = parsed
	}

	runID := r.URL.Query().Get("run_id")
	samples, err := thStore.GetTelemetryHistory(r.Context(), runID, limit)
	if err != nil {
		logger.Error("web: failed to get telemetry history", "run_id", runID, "error", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to get telemetry history")
		return
	}
	if samples == nil {
		samples = []*monitor.TelemetrySample{}
	}
	writeJSON(w, http.StatusOK, samples)
}
