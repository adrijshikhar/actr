package web

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/webauth"
)

const maxLoginBody = 4 << 10

type nameResponse struct {
	Name          string       `json:"name"`
	OwnName       bool         `json:"own_name"`
	RunnerVersion string       `json:"runner_version"`
	WebVersion    string       `json:"web_version"`
	Role          webauth.Role `json:"role"`
	Unencrypted   bool         `json:"unencrypted"`
}

// healthResponse is public: nothing about the server may be added to it.
type healthResponse struct {
	OK          bool `json:"ok"`
	Unencrypted bool `json:"unencrypted,omitempty"` // the login page warns before a key is sent
}

// handleLogin exchanges an access key or a one-time code for a session.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Key  string `json:"key"`
		Code string `json:"code"`
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxLoginBody))
	if err != nil || json.Unmarshal(data, &body) != nil || (body.Key == "") == (body.Code == "") {
		writeJSONError(w, http.StatusBadRequest, "send either a key or a code")
		return
	}

	logIn, candidate := s.auth.LogIn, body.Key
	if body.Code != "" {
		logIn, candidate = s.auth.UseCode, body.Code
	}
	login, ok, err := logIn(candidate)
	if err != nil {
		logger.Error("web: login failed", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "login failed; see the server log")
		return
	}
	if !ok {
		s.slowWrongKey(r.Context())
		writeCodedError(w, http.StatusUnauthorized, "wrong key", "wrong_key")
		return
	}
	http.SetCookie(w, s.sessionCookie(login.SessionID, int(sessionLifetime/time.Second), r))
	writeJSON(w, http.StatusOK, map[string]string{"proof": login.Proof, "role": string(login.Role)})
}

// handleLogout ends the session of the cookie.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.sessionCookieName()); err == nil {
		if err := s.auth.LogOut(c.Value); err != nil {
			logger.Error("web: logout failed", "error", err)
			writeJSONError(w, http.StatusInternalServerError, "logout failed; see the server log")
			return
		}
	}
	http.SetCookie(w, s.sessionCookie("", -1, r))
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleName tells the page which server it talks to and what the caller may do there.
func (s *Server) handleName(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(roleContextKey{}).(webauth.Role)
	resp := nameResponse{
		Name:        s.cfg.Name,
		OwnName:     s.cfg.Name != "",
		WebVersion:  s.cfg.Version,
		Role:        role,
		Unencrypted: s.unencrypted(),
	}
	if resp.Name == "" {
		hostname, err := os.Hostname()
		if err != nil {
			logger.Warn("web: failed to read the host name", "error", err)
		}
		resp.Name = config.NameFromHost(hostname)
	}
	if provider := s.resolveSnapshotProvider(); provider != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 500*time.Millisecond)
		defer cancel()
		// A stopped daemon has no version; that is not an error of this request.
		if snap, err := provider.GetDaemonSnapshot(ctx); err == nil && snap != nil {
			resp.RunnerVersion = snap.Version
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

// unencrypted: others reach the server over plain HTTP and nobody said that this is fine.
func (s *Server) unencrypted() bool {
	return s.remote && s.cfg.PublicURL == "" && !s.cfg.AllowHTTP
}

// warnAtStart says what is missing when others can reach the server.
func (s *Server) warnAtStart() {
	if !s.remote {
		return
	}
	// A damaged auth.json is logged by the store.
	usable := func(k webauth.Key) bool { return k.Expires.IsZero() || s.now().Before(k.Expires) }
	if keys, err := s.auth.Keys(); err == nil && !slices.ContainsFunc(keys, usable) {
		logger.Warn(`no access key yet: run "actr keys create main --role admin" on this computer`)
	}
	if s.unencrypted() {
		logger.Warn("others in this network can read your access key")
	}
}

func writeCodedError(w http.ResponseWriter, status int, msg, code string) {
	writeJSON(w, status, errorResponse{Error: msg, Code: code})
}
