package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/servers"
	"github.com/adrijshikhar/actr/internal/webauth"
)

const (
	maxRequestBody = 4 << 10
	maxNameAnswer  = 64 << 10
)

// askTimeout bounds the whole question to another server; tests shorten it.
var askTimeout = 5 * time.Second

// askClient sends a saved key to the saved address only: no proxy, no redirect.
var askClient = &http.Client{
	Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

type savedServerEntry struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}

type savedServerResponse struct {
	Name    string       `json:"name"`
	Address string       `json:"address"`
	Role    webauth.Role `json:"role"`
}

type serverRequest struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	Key     string `json:"key"`
}

// serverRoutes registers the routes for the saved servers.
func (s *Server) serverRoutes() {
	s.handle("GET /api/servers", webauth.Admin, s.serverStore(s.handleServersList))
	s.handle("POST /api/servers", webauth.Admin, s.serverStore(s.handleServerAdd))
	s.handle("PUT /api/servers/{name}", webauth.Admin, s.serverStore(s.handleServerUpdate))
	s.handle("DELETE /api/servers/{name}", webauth.Admin, s.serverStore(s.handleServerRemove))
}

func (s *Server) serverStore(h func(http.ResponseWriter, *http.Request, *servers.Store)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.requireLogin(w, r); !ok {
			return
		}
		if s.cfg.ConfigDir == "" {
			writeJSONError(w, http.StatusServiceUnavailable, "saved servers need a config folder")
			return
		}
		h(w, r, servers.Open(s.cfg.ConfigDir))
	}
}

// readBody decodes a small JSON body; its error is not passed on, as it can quote a key.
func readBody(w http.ResponseWriter, r *http.Request, into any) bool {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBody))
	if err != nil || json.Unmarshal(data, into) != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}

func writeServerError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, servers.ErrNoSuchServer):
		writeCodedError(w, http.StatusNotFound, err.Error(), "unknown_server")
	case errors.Is(err, servers.ErrNameTaken):
		writeCodedError(w, http.StatusConflict, err.Error(), "name_taken")
	default:
		logger.Error("web: saved servers", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "saved servers failed; see the server log")
	}
}

func (s *Server) handleServersList(w http.ResponseWriter, _ *http.Request, store *servers.Store) {
	list, err := store.List()
	if err != nil {
		writeServerError(w, err)
		return
	}
	entries := make([]savedServerEntry, 0, len(list))
	for _, v := range list {
		entries = append(entries, savedServerEntry{Name: v.Name, Address: v.Address})
	}
	writeJSON(w, http.StatusOK, map[string]any{"servers": entries})
}

// checkServerName answers a name that cannot be saved, before the other server is asked.
func checkServerName(w http.ResponseWriter, name string) bool {
	if name != "" && config.ValidateName(name) != nil {
		// The name is not repeated: someone may have pasted a key here.
		writeCodedError(w, http.StatusBadRequest, "use lowercase letters, digits and hyphens", "bad_name")
		return false
	}
	return true
}

func parseServerAddress(w http.ResponseWriter, raw string) (string, bool) {
	address, err := servers.ParseAddress(raw)
	if err != nil {
		writeCodedError(w, http.StatusBadRequest, err.Error(), "bad_address")
		return "", false
	}
	return address, true
}

func (s *Server) handleServerAdd(w http.ResponseWriter, r *http.Request, store *servers.Store) {
	var body serverRequest
	if !readBody(w, r, &body) || !checkServerName(w, body.Name) {
		return
	}
	address, ok := parseServerAddress(w, body.Address)
	if !ok {
		return
	}
	key := strings.TrimSpace(body.Key)
	if key == "" {
		writeCodedError(w, http.StatusBadRequest, "the access key of that server is needed", "key_needed")
		return
	}
	own, role, ok := askServer(w, r.Context(), address, key)
	if !ok {
		return
	}
	v := servers.Server{Name: body.Name, Address: address, Key: key}
	if v.Name == "" {
		v.Name = own
	}
	if err := store.Add(v); err != nil {
		writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, savedServerResponse{Name: v.Name, Address: v.Address, Role: role})
}

func (s *Server) handleServerUpdate(w http.ResponseWriter, r *http.Request, store *servers.Store) {
	name := r.PathValue("name")
	var body serverRequest
	if !readBody(w, r, &body) || !checkServerName(w, body.Name) {
		return
	}
	saved, err := store.Get(name)
	if err != nil {
		writeServerError(w, err)
		return
	}
	key, address := strings.TrimSpace(body.Key), saved.Address
	if body.Address != "" {
		given, ok := parseServerAddress(w, body.Address)
		if !ok {
			return
		}
		// The saved key must not go to an address it was not given for.
		if given != saved.Address && key == "" {
			writeCodedError(w, http.StatusBadRequest, "a new address needs its access key", "key_needed")
			return
		}
		address = given
	}
	var role webauth.Role
	if key != "" {
		var ok bool
		if _, role, ok = askServer(w, r.Context(), address, key); !ok {
			return
		}
	}
	var next servers.Server
	// Only what was given is written; a key goes with the address it was checked against.
	err = store.Update(name, func(v servers.Server) servers.Server {
		if key != "" {
			v.Address, v.Key = address, key
		}
		if body.Name != "" {
			v.Name = body.Name
		}
		next = v
		return v
	})
	if err != nil {
		writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, savedServerResponse{Name: next.Name, Address: next.Address, Role: role})
}

func (s *Server) handleServerRemove(w http.ResponseWriter, r *http.Request, store *servers.Store) {
	name := r.PathValue("name")
	if err := store.Remove(name); err != nil {
		writeServerError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": name})
}

// askServer asks the server at address for its name and the role of key.
// It answers the request itself when that fails.
func askServer(w http.ResponseWriter, ctx context.Context, address, key string) (string, webauth.Role, bool) {
	fail := func(msg, code string) (string, webauth.Role, bool) {
		writeCodedError(w, http.StatusBadGateway, msg, code)
		return "", "", false
	}
	const wrongKey, noAnswer, notActr = "that server does not accept this key", "no answer from this address", "there is no actr at this address"
	if strings.ContainsFunc(key, unicode.IsControl) {
		return fail(wrongKey, "wrong_key")
	}
	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address+"/api/name", nil)
	if err != nil {
		return fail(notActr, "not_actr")
	}
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := askClient.Do(req) // #nosec G704 -- asking the address an admin entered is the purpose
	if err != nil {
		return fail(noAnswer, "no_answer")
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxNameAnswer))
	media, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	switch {
	case err != nil:
		return fail(noAnswer, "no_answer")
	case resp.StatusCode == http.StatusUnauthorized:
		return fail(wrongKey, "wrong_key")
	case resp.StatusCode == http.StatusNotFound && media == "application/json":
		return fail("that server needs a newer actr", "too_old")
	}
	var answer nameResponse
	if resp.StatusCode != http.StatusOK || media != "application/json" || json.Unmarshal(data, &answer) != nil || config.ValidateName(answer.Name) != nil {
		return fail(notActr, "not_actr")
	}
	role, err := webauth.ParseRole(string(answer.Role))
	if err != nil {
		return fail(notActr, "not_actr")
	}
	return answer.Name, role, true
}
