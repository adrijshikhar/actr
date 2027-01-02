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
	var body struct {
		// A pointer, so that it stays nil when all three history fields are left out.
		*RetentionLimits
		// Raw, to tell a field that is left out from null. It hides the embedded one.
		MaxCacheGB json.RawMessage `json:"max_cache_gb"`
	}
	if err := decoder.Decode(&body); err != nil || !errors.Is(decoder.Decode(new(json.RawMessage)), io.EOF) {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	cacheGB, err := parseCacheGB(body.MaxCacheGB)
	if err != nil {
		writeLimitsError(w, err)
		return
	}
	saved, err := s.cfg.Limits.Save(r.Context(), body.RetentionLimits, cacheGB)
	if err != nil {
		writeLimitsError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

const maxCacheGB = 10_000

// parseCacheGB returns nil when the field is left out and 0 for null, which removes the limit.
func parseCacheGB(raw json.RawMessage) (*int64, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var gb *int64
	if err := json.Unmarshal(raw, &gb); err != nil {
		return nil, ErrLimitsInvalid
	}
	if gb == nil {
		return new(int64), nil
	}
	if *gb < 1 || *gb > maxCacheGB {
		return nil, ErrLimitsInvalid
	}
	return gb, nil
}

func writeLimitsError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrLimitsInvalid) {
		writeJSONError(w, http.StatusBadRequest, ErrLimitsInvalid.Error())
		return
	}
	logger.Error("web: history limits failed", "error", err)
	writeJSONError(w, http.StatusInternalServerError, "internal error")
}
