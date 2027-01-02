package web

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/adrijshikhar/actr/internal/logger"
)

// LockService takes the lock of the start and stop buttons, for a restart that the update does.
func LockService() (unlock func()) {
	serviceMu.Lock()
	return serviceMu.Unlock
}

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if s.hasUpdates(w) {
		s.writeUpdateStatus(w, r, http.StatusOK)
	}
}

func (s *Server) handleUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if !s.hasUpdates(w) || !s.requireLocalOrigin(w, r) {
		return
	}
	status, err := s.cfg.Updates.Check(r.Context())
	if err != nil {
		writeUpdateError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, status)
}

func (s *Server) handleUpdateInstall(w http.ResponseWriter, r *http.Request) {
	if !s.hasUpdates(w) || !s.requireLocalOrigin(w, r) {
		return
	}
	var req struct {
		When string `json:"when"`
	}
	if !decodeUpdateBody(w, r, &req) {
		return
	}
	if req.When != "now" && req.When != "idle" {
		writeJSONError(w, http.StatusBadRequest, "when must be now or idle")
		return
	}
	if err := s.cfg.Updates.Install(r.Context(), req.When == "idle"); err != nil {
		writeUpdateError(w, err)
		return
	}
	s.writeUpdateStatus(w, r, http.StatusAccepted)
}

func (s *Server) handleUpdateCancel(w http.ResponseWriter, r *http.Request) {
	if !s.hasUpdates(w) || !s.requireLocalOrigin(w, r) {
		return
	}
	if err := s.cfg.Updates.Cancel(r.Context()); err != nil {
		writeUpdateError(w, err)
		return
	}
	s.writeUpdateStatus(w, r, http.StatusOK)
}

func (s *Server) handleUpdatePolicy(w http.ResponseWriter, r *http.Request) {
	if !s.hasUpdates(w) || !s.requireLocalOrigin(w, r) {
		return
	}
	var req struct {
		Policy UpdatePolicy `json:"policy"`
	}
	if !decodeUpdateBody(w, r, &req) {
		return
	}
	if err := s.cfg.Updates.SetPolicy(r.Context(), req.Policy); err != nil {
		writeUpdateError(w, err)
		return
	}
	s.writeUpdateStatus(w, r, http.StatusOK)
}

func (s *Server) hasUpdates(w http.ResponseWriter) bool {
	if s.cfg.Updates == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "not available")
		return false
	}
	return true
}

func (s *Server) writeUpdateStatus(w http.ResponseWriter, r *http.Request, code int) {
	status, err := s.cfg.Updates.Status(r.Context())
	if err != nil {
		writeUpdateError(w, err)
		return
	}
	writeJSON(w, code, status)
}

func decodeUpdateBody(w http.ResponseWriter, r *http.Request, into any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil || !errors.Is(dec.Decode(&struct{}{}), io.EOF) {
		writeJSONError(w, http.StatusBadRequest, "invalid request")
		return false
	}
	return true
}

func writeUpdateError(w http.ResponseWriter, err error) {
	for _, known := range []struct {
		err  error
		code int
	}{
		{ErrUpdateBusy, http.StatusConflict},
		{ErrUpdateNone, http.StatusConflict},
		{ErrUpdateBlocked, http.StatusConflict},
		{ErrUpdateNoCancel, http.StatusConflict},
		{ErrUpdatePolicy, http.StatusBadRequest},
		{ErrUpdateCheck, http.StatusBadGateway},
	} {
		if errors.Is(err, known.err) {
			if known.code == http.StatusBadGateway {
				logger.Error("web: update check failed", "error", err)
			}
			writeJSONError(w, known.code, known.err.Error())
			return
		}
	}
	logger.Error("web: update failed", "error", err)
	writeJSONError(w, http.StatusInternalServerError, "internal error")
}
