package web

import (
	"net/http"
	"sync"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/service"
)

var (
	serviceMu         sync.Mutex
	serviceStatusFunc = service.Status
	serviceStartFunc  = service.Start
	serviceStopFunc   = service.Stop
)

type serviceStatusResponse struct {
	Status string `json:"status"`
}

type serviceActionResponse struct {
	Status string `json:"status"`
}

// handleServiceStatus returns the running status of the actr background daemon service.
// Uses DaemonController if configured, otherwise falls back to service.Status().
func (s *Server) handleServiceStatus(w http.ResponseWriter, r *http.Request) {
	var (
		status string
		err    error
	)

	if s.cfg.DaemonController != nil {
		status, err = s.cfg.DaemonController.Status()
	} else {
		status, err = serviceStatusFunc()
	}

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
// Uses DaemonController if configured, otherwise falls back to service.Start().
func (s *Server) handleServiceStart(w http.ResponseWriter, r *http.Request) {
	if !s.requireLocalOrigin(w, r) {
		return
	}
	serviceMu.Lock()
	defer serviceMu.Unlock()

	var err error
	if s.cfg.DaemonController != nil {
		err = s.cfg.DaemonController.Start()
	} else {
		err = serviceStartFunc()
	}

	if err != nil {
		logger.Error("web: failed to start service", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, serviceActionResponse{
		Status: "started",
	})
}

// handleServiceStop stops the actr background daemon service.
// Uses DaemonController if configured, otherwise falls back to service.Stop().
func (s *Server) handleServiceStop(w http.ResponseWriter, r *http.Request) {
	if !s.requireLocalOrigin(w, r) {
		return
	}
	serviceMu.Lock()
	defer serviceMu.Unlock()

	var err error
	if s.cfg.DaemonController != nil {
		err = s.cfg.DaemonController.Stop()
	} else {
		err = serviceStopFunc()
	}

	if err != nil {
		logger.Error("web: failed to stop service", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, serviceActionResponse{
		Status: "stopped",
	})
}
