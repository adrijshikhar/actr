package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/adrijshikhar/actr/internal/logger"
)

const maxStorageBody = 4 << 10

func (s *Server) handleStorage(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Storage == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "not available")
		return
	}
	s.writeStorageStatus(w, r, http.StatusOK)
}

func (s *Server) handleStorageCleanUp(w http.ResponseWriter, r *http.Request) {
	if !s.requireLocalOrigin(w, r) {
		return
	}
	if s.cfg.Storage == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "not available")
		return
	}
	var body struct {
		Items []StorageItemID `json:"items"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxStorageBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || decoder.Decode(&struct{}{}) != io.EOF {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := s.cfg.Storage.CleanUp(r.Context(), body.Items); err != nil {
		writeStorageError(w, err)
		return
	}
	s.writeStorageStatus(w, r, http.StatusAccepted)
}

func (s *Server) handleStorageCaches(w http.ResponseWriter, r *http.Request) {
	if !s.requireLocalOrigin(w, r) {
		return
	}
	if s.cfg.Storage == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "not available")
		return
	}
	var body struct {
		Separate *bool `json:"separate"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxStorageBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&body); err != nil || decoder.Decode(&struct{}{}) != io.EOF || body.Separate == nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if err := s.cfg.Storage.SetSeparateCaches(r.Context(), *body.Separate); err != nil {
		writeStorageError(w, err)
		return
	}
	s.writeStorageStatus(w, r, http.StatusOK)
}

func (s *Server) writeStorageStatus(w http.ResponseWriter, r *http.Request, code int) {
	status, err := s.cfg.Storage.Status(r.Context())
	if err != nil {
		writeStorageError(w, err)
		return
	}
	writeJSON(w, code, status)
}

func writeStorageError(w http.ResponseWriter, err error) {
	for _, known := range []struct {
		err     error
		code    int
		message string
	}{
		{ErrStorageBusy, http.StatusConflict, "A clean-up is already running."},
		{ErrStorageJobsRunning, http.StatusConflict, "Jobs are running."},
		{ErrStorageItem, http.StatusBadRequest, "Unknown storage item."},
		{ErrStorageDaemonUnknown, http.StatusServiceUnavailable, "Cannot tell which jobs are running."},
	} {
		if errors.Is(err, known.err) {
			writeJSONError(w, known.code, known.message)
			return
		}
	}
	logger.Error("web: storage request failed", "error", err)
	writeJSONError(w, http.StatusInternalServerError, "internal error")
}
