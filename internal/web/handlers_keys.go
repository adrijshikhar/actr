package web

import (
	"errors"
	"net/http"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/webauth"
)

// maxExpiresDays keeps the lifetime far from the overflow of time.Duration.
const maxExpiresDays = 36500

type keyEntry struct {
	Name     string       `json:"name"`
	Role     webauth.Role `json:"role"`
	Created  *time.Time   `json:"created"`
	Expires  *time.Time   `json:"expires"`
	LastUsed *time.Time   `json:"last_used"`
	Current  bool         `json:"current"`
}

type newKeyResponse struct {
	Name string       `json:"name"`
	Role webauth.Role `json:"role"`
	Key  string       `json:"key"`
}

type rotatedKeyResponse struct {
	newKeyResponse
	Current bool `json:"current"` // the caller logged in with this key
}

// keyRoutes registers the routes for the access keys of this server.
func (s *Server) keyRoutes() {
	s.handle("GET /api/keys", webauth.Admin, s.withLogin(s.handleKeysList))
	s.handle("POST /api/keys", webauth.Admin, s.withLogin(s.handleKeyCreate))
	s.handle("POST /api/keys/{name}/rotate", webauth.Admin, s.withLogin(s.handleKeyRotate))
	s.handle("DELETE /api/keys/{name}", webauth.Admin, s.withLogin(s.handleKeyRevoke))
}

func (s *Server) withLogin(h func(http.ResponseWriter, *http.Request, webauth.Access)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if access, ok := s.requireLogin(w, r); ok {
			h(w, r, access)
		}
	}
}

func writeKeyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, webauth.ErrNoSuchKey):
		writeCodedError(w, http.StatusNotFound, err.Error(), "no_such_key")
	case errors.Is(err, webauth.ErrNameTaken):
		writeCodedError(w, http.StatusConflict, err.Error(), "name_taken")
	default:
		logger.Error("web: access keys", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "access keys failed; see the server log")
	}
}

// timeOrNull turns an unset time into null.
func timeOrNull(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

func (s *Server) handleKeysList(w http.ResponseWriter, _ *http.Request, access webauth.Access) {
	keys, err := s.auth.Keys()
	if err != nil {
		writeKeyError(w, err)
		return
	}
	entries := make([]keyEntry, 0, len(keys))
	for _, k := range keys {
		entries = append(entries, keyEntry{
			Name: k.Name, Role: k.Role, Current: access.KeyName == k.Name,
			Created: timeOrNull(k.Created), Expires: timeOrNull(k.Expires), LastUsed: timeOrNull(k.LastUsed),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": entries})
}

func (s *Server) handleKeyCreate(w http.ResponseWriter, r *http.Request, _ webauth.Access) {
	var body struct {
		Name        string `json:"name"`
		Role        string `json:"role"`
		ExpiresDays int    `json:"expires_days"`
	}
	if !readBody(w, r, &body) {
		return
	}
	if config.ValidateName(body.Name) != nil {
		writeCodedError(w, http.StatusBadRequest, "use lowercase letters, digits and hyphens", "bad_name")
		return
	}
	role, err := webauth.ParseRole(body.Role)
	if err != nil {
		writeCodedError(w, http.StatusBadRequest, "the role is observer or admin", "bad_role")
		return
	}
	if body.ExpiresDays < 0 || body.ExpiresDays > maxExpiresDays {
		writeJSONError(w, http.StatusBadRequest, "invalid number of days")
		return
	}
	key, err := s.auth.CreateKey(body.Name, role, time.Duration(body.ExpiresDays)*24*time.Hour)
	if err != nil {
		writeKeyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newKeyResponse{Name: body.Name, Role: role, Key: key})
}

func (s *Server) handleKeyRotate(w http.ResponseWriter, r *http.Request, access webauth.Access) {
	name := r.PathValue("name")
	key, rotated, err := s.auth.Rotate(name)
	if err != nil {
		writeKeyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rotatedKeyResponse{
		newKeyResponse: newKeyResponse{Name: rotated.Name, Role: rotated.Role, Key: key},
		Current:        access.KeyName == name,
	})
}

func (s *Server) handleKeyRevoke(w http.ResponseWriter, r *http.Request, access webauth.Access) {
	name := r.PathValue("name")
	if name == access.KeyName {
		writeCodedError(w, http.StatusConflict, "this is the key you are logged in with", "current_key")
		return
	}
	if err := s.auth.RevokeKey(name); err != nil {
		writeKeyError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": name})
}
