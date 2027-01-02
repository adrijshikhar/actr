package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/adrijshikhar/actr/internal/logger"
)

const maxCacheBody = 4 << 10

func (s *Server) cacheManager() CacheManager {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg.Cache
}

func (s *Server) handleCacheStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	cm := s.cacheManager()
	if cm == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "not available")
		return
	}
	status, err := cm.Status(r.Context())
	if err != nil {
		writeCacheError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleCacheClean(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	if !s.requireLocalOrigin(w, r) {
		return
	}
	cm := s.cacheManager()
	if cm == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "not available")
		return
	}
	var req CacheCleanRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxCacheBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	result, err := cm.Clean(r.Context(), req)
	if err != nil {
		writeCacheError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeCacheError(w http.ResponseWriter, err error) {
	for _, known := range []struct {
		err     error
		code    int
		message string
	}{
		{ErrCacheBusy, http.StatusConflict, "A cache clean is already running."},
		{ErrCacheJobsRunning, http.StatusConflict, "Jobs are running."},
		{ErrCacheInvalidRequest, http.StatusBadRequest, "Invalid cache clean request."},
		{ErrCacheDaemonUnknown, http.StatusServiceUnavailable, "Cannot tell which jobs are running."},
	} {
		if errors.Is(err, known.err) {
			writeJSONError(w, known.code, known.message)
			return
		}
	}
	logger.Error("web: cache request failed", "error", err)
	writeJSONError(w, http.StatusInternalServerError, "internal error")
}
