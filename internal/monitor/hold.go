package monitor

import (
	"encoding/json"
	"net/http"
	"time"
)

const maxHoldSeconds = 600

// Holder stops the daemon from taking new jobs for a limited time.
type Holder interface {
	Hold(d time.Duration) (active, polling int)
	Release()
}

type holdRequest struct {
	Seconds int `json:"seconds"`
}

type holdResponse struct {
	Active  int `json:"active"`
	Polling int `json:"polling"`
}

// SetHolder connects the daemon's job loops to POST /hold. Without one the route answers 404.
func (s *Server) SetHolder(h Holder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.holder = h
}

func (s *Server) registerHold(mux *http.ServeMux) {
	mux.HandleFunc("POST /hold", s.handleHold)
	mux.HandleFunc("DELETE /hold", s.handleHoldRelease)
}

func (s *Server) currentHolder() Holder {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.holder
}

func (s *Server) handleHold(w http.ResponseWriter, r *http.Request) {
	h := s.currentHolder()
	if h == nil {
		http.NotFound(w, r)
		return
	}
	var req holdRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil ||
		req.Seconds < 1 || req.Seconds > maxHoldSeconds {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	active, polling := h.Hold(time.Duration(req.Seconds) * time.Second)
	w.Header().Set("Content-Type", "application/json")
	// A failed write means that the caller is gone; the hold then ends by itself.
	_ = json.NewEncoder(w).Encode(holdResponse{Active: active, Polling: polling})
}

func (s *Server) handleHoldRelease(w http.ResponseWriter, r *http.Request) {
	h := s.currentHolder()
	if h == nil {
		http.NotFound(w, r)
		return
	}
	h.Release()
	w.WriteHeader(http.StatusNoContent)
}
