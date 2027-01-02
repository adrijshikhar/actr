package web

import (
	"net/http"

	"github.com/adrijshikhar/actr/internal/webauth"
)

// requireLogin is for routes that need an admin login even when the server asks for
// none otherwise. It answers 401 or 403 itself and returns false.
func (s *Server) requireLogin(w http.ResponseWriter, r *http.Request) (webauth.Access, bool) {
	check, hasBearer := s.credentials(r)
	access, valid := check()
	if !valid {
		code := "login_key"
		if !s.remote {
			code = "login_local"
		}
		if hasBearer {
			s.slowWrongKey(r.Context())
			code = "wrong_key"
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="actr"`)
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", code)
		return webauth.Access{}, false
	}
	if !access.Role.Allows(webauth.Admin) {
		writeCodedError(w, http.StatusForbidden, "this key may only look", "role")
		return webauth.Access{}, false
	}
	return access, true
}
