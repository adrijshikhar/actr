package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/adrijshikhar/actr/internal/logger"
)

func (s *Server) handleLimits(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Limits == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "not available")
		return
	}
	limits, err := s.cfg.Limits.Limits(r.Context())
	if err != nil {
		writeLimitsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, limits)
}

func (s *Server) handleLimitsPreview(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Limits == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "not available")
		return
	}
	query := r.URL.Query()
	var limits RetentionLimits
	var errRuns, errLog, errDays error
	limits.MaxRuns, errRuns = strconv.Atoi(query.Get("max_runs"))
	limits.MaxLogMB, errLog = strconv.ParseInt(query.Get("max_log_mb"), 10, 64)
	limits.MaxMetricDays, errDays = strconv.Atoi(query.Get("max_metric_days"))
	if errors.Join(errRuns, errLog, errDays) != nil {
		writeLimitsError(w, ErrLimitsInvalid)
		return
	}
	count, err := s.cfg.Limits.Preview(r.Context(), limits)
	if err != nil {
		writeLimitsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"runs_to_delete": count})
}

func (s *Server) handleLimitsSave(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Limits == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "not available")
		return
	}
	if !s.requireLocalOrigin(w, r) {
		return
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	decoder.DisallowUnknownFields()
	var limits RetentionLimits
	if err := decoder.Decode(&limits); err != nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	saved, err := s.cfg.Limits.Save(r.Context(), limits)
	if err != nil {
		writeLimitsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func writeLimitsError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrLimitsInvalid) {
		writeJSONError(w, http.StatusBadRequest, ErrLimitsInvalid.Error())
		return
	}
	logger.Error("web: history limits failed", "error", err)
	writeJSONError(w, http.StatusInternalServerError, "internal error")
}
