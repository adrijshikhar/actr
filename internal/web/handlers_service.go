package web

import (
	"net/http"
	"sync"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/service"
)

var serviceMu sync.Mutex

type serviceStatusResponse struct {
	Status string `json:"status"`
}

type serviceActionResponse struct {
	Status string `json:"status"`
}

func (s *Server) serviceStatus() (string, error) {
	if s.cfg.DaemonController != nil {
		return s.cfg.DaemonController.Status()
	}
	if s.serviceStatusFn != nil {
		return s.serviceStatusFn()
	}
	return service.Status()
}

func (s *Server) serviceStart() error {
	if s.cfg.DaemonController != nil {
		return s.cfg.DaemonController.Start()
	}
	if s.serviceStartFn != nil {
		return s.serviceStartFn()
	}
	return service.Start()
}

func (s *Server) serviceStop() error {
	if s.cfg.DaemonController != nil {
		return s.cfg.DaemonController.Stop()
	}
	if s.serviceStopFn != nil {
		return s.serviceStopFn()
	}
	return service.Stop()
}

// handleServiceStatus returns the running status of the actr background daemon service.
// Uses DaemonController if configured, otherwise falls back to s.serviceStatusFn (defaulting to service.Status()).
func (s *Server) handleServiceStatus(w http.ResponseWriter, r *http.Request) {
	status, err := s.serviceStatus()
	if err != nil {
		logger.Error("web: failed to get service status", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to get service status")
		return
	}

	writeJSON(w, http.StatusOK, serviceStatusResponse{
		Status: status,
	})
}

// handleServiceStart starts the actr background daemon service.
// Uses DaemonController if configured, otherwise falls back to s.serviceStartFn (defaulting to service.Start()).
func (s *Server) handleServiceStart(w http.ResponseWriter, r *http.Request) {
	if !s.requireLocalOrigin(w, r) {
		return
	}
	serviceMu.Lock()
	defer serviceMu.Unlock()

	if err := s.serviceStart(); err != nil {
		logger.Error("web: failed to start service", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, serviceActionResponse{
		Status: "started",
	})
}

// handleServiceStop stops the actr background daemon service.
// Uses DaemonController if configured, otherwise falls back to s.serviceStopFn (defaulting to service.Stop()).
func (s *Server) handleServiceStop(w http.ResponseWriter, r *http.Request) {
	if !s.requireLocalOrigin(w, r) {
		return
	}
	serviceMu.Lock()
	defer serviceMu.Unlock()

	if err := s.serviceStop(); err != nil {
		logger.Error("web: failed to stop service", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, serviceActionResponse{
		Status: "stopped",
	})
}
