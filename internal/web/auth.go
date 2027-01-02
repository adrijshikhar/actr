package web

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/webauth"
)

const (
	sessionHeader      = "X-Actr-Session"
	sessionLifetime    = 30 * 24 * time.Hour
	apiCatchAll        = "/api/"
	streamRecheckEvery = 5 * time.Second
	freeWrongKeys      = 20
)

type roleContextKey struct{}

// wrongKeys counts the wrong keys of the current minute.
type wrongKeys struct {
	mu    sync.Mutex
	since time.Time
	count int
}

func (s *Server) setupAuth() {
	s.auth = webauth.Open(s.cfg.ConfigDir)
	s.roles = map[string]webauth.Role{}
	s.remote = !isLoopbackHost(s.cfg.Host) || s.cfg.PublicURL != ""
	s.auth.NoLocal = s.remote
	s.now = time.Now
	s.sleep = sleepContext
	s.streamRecheck = streamRecheckEvery
}

// handle registers an API route with the least role that may use it; "" is open to all.
func (s *Server) handle(pattern string, min webauth.Role, h http.HandlerFunc) {
	s.roles[pattern] = min
	s.mux.HandleFunc(pattern, h)
}

func isLoopbackHost(host string) bool {
	host = strings.Trim(host, "[]")
	if host == "" || host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// address is host:port as configured, with brackets around an IPv6 host.
func (s *Server) address() string {
	return net.JoinHostPort(strings.Trim(s.cfg.Host, "[]"), strconv.Itoa(s.cfg.Port))
}

// hostAllowed guards a loopback server against DNS rebinding.
func (s *Server) hostAllowed(r *http.Request) bool {
	if !isLoopbackHost(s.cfg.Host) {
		return true
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "127.0.0.1" || host == "localhost" || host == "::1" || (host != "" && host == strings.Trim(s.cfg.Host, "[]")) {
		return true
	}
	public, err := url.Parse(s.cfg.PublicURL)
	return err == nil && public.Hostname() != "" && strings.EqualFold(host, public.Hostname())
}

// normalOrigin is scheme://host in lower case without the default HTTPS port.
func normalOrigin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	origin := strings.ToLower(u.Scheme + "://" + u.Host)
	if strings.HasPrefix(origin, "https://") {
		origin = strings.TrimSuffix(origin, ":443")
	}
	return origin
}

// requireLocalOrigin validates that requests do not originate from external cross-origin browser contexts.
func (s *Server) requireLocalOrigin(w http.ResponseWriter, r *http.Request) bool {
	// Block explicit cross-site browser requests via Fetch Metadata
	switch r.Header.Get("Sec-Fetch-Site") {
	case "cross-site":
		writeJSONError(w, http.StatusForbidden, "cross-origin requests are forbidden")
		return false
	case "same-origin":
		// Only a browser sets this header. It holds behind a proxy that rewrites Host.
		return true
	}

	// Validate Origin header if present
	if origin := r.Header.Get("Origin"); origin != "" {
		u, err := url.Parse(origin)
		if err != nil {
			writeJSONError(w, http.StatusForbidden, "invalid origin")
			return false
		}

		if strings.EqualFold(u.Host, r.Host) {
			return true
		}
		if public := normalOrigin(s.cfg.PublicURL); public != "" && normalOrigin(origin) == public {
			return true
		}

		uHost := u.Hostname()
		if uHost != "127.0.0.1" && uHost != "localhost" && uHost != "::1" {
			writeJSONError(w, http.StatusForbidden, "cross-origin requests are forbidden")
			return false
		}

		if s.cfg.DevProxyURL != "" {
			if u.Port() == "5174" || u.Port() == "5173" {
				return true
			}
			if pu, err := url.Parse(s.cfg.DevProxyURL); err == nil && strings.EqualFold(pu.Host, u.Host) {
				return true
			}
		}

		writeJSONError(w, http.StatusForbidden, "cross-origin requests are forbidden")
		return false
	}
	return true
}

func (s *Server) sessionCookieName() string {
	// Behind a proxy the browser knows the public port; the listener port may change.
	if public, err := url.Parse(s.cfg.PublicURL); err == nil && s.cfg.PublicURL != "" {
		port := public.Port()
		if port == "" {
			port = "443"
		}
		return "actr_session_" + port
	}
	port := s.cfg.Port
	s.mu.Lock()
	if s.listener != nil {
		if addr, ok := s.listener.Addr().(*net.TCPAddr); ok {
			port = addr.Port
		}
	}
	s.mu.Unlock()
	return "actr_session_" + strconv.Itoa(port)
}

func (s *Server) sessionCookie(value string, maxAge int, r *http.Request) *http.Cookie {
	return &http.Cookie{ // #nosec G124 -- Secure is set when TLS is active or the public URL is HTTPS
		Name:     s.sessionCookieName(),
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   r.TLS != nil || s.cfg.PublicURL != "",
	}
}

// credentials copies what the request logs in with, so that an open stream can check it again.
// A sent Bearer key alone decides; hasKey says that there is one.
func (s *Server) credentials(r *http.Request) (check func() (webauth.Access, bool), hasKey bool) {
	var session string
	if c, err := r.Cookie(s.sessionCookieName()); err == nil {
		session = c.Value
	}
	proof := r.Header.Get(sessionHeader)
	bearer, hasBearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	bearer = strings.TrimSpace(bearer)

	check = func() (webauth.Access, bool) {
		if hasBearer {
			return s.auth.CheckKey(bearer)
		}
		if session != "" && proof != "" {
			if access, ok := s.auth.CheckSession(session, proof); ok {
				return access, true
			}
		}
		return webauth.Access{}, false
	}
	return check, hasBearer
}

// slowWrongKey delays the answer to a wrong key once there were too many in a minute.
func (s *Server) slowWrongKey(ctx context.Context) {
	s.wrong.mu.Lock()
	if now := s.now(); now.Sub(s.wrong.since) >= time.Minute {
		s.wrong.since, s.wrong.count = now, 0
	}
	s.wrong.count++
	count := s.wrong.count
	s.wrong.mu.Unlock()

	if count <= freeWrongKeys {
		return
	}
	if count == freeWrongKeys+1 {
		logger.Warn("web: many wrong access keys in one minute; answering them slowly")
	}
	s.sleep(ctx, time.Second)
}

func sleepContext(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

// authorize checks login and role of an API request and answers it when they do not pass.
// The returned request carries the role; stop ends the watch over an open stream.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) (_ *http.Request, stop func(), ok bool) {
	stop = func() {}
	_, pattern := s.mux.Handler(r)
	min, known := s.roles[pattern]
	switch {
	case !known && pattern == apiCatchAll:
		min = webauth.Observer
	case !known:
		min = webauth.Admin
	case min == "":
		return r, stop, true
	}

	check, hasBearer := s.credentials(r)
	if !s.remote && !hasBearer {
		return r.WithContext(context.WithValue(r.Context(), roleContextKey{}, webauth.Admin)), stop, true
	}

	access, valid := check()
	if !valid {
		code := "login_key"
		if hasBearer {
			s.slowWrongKey(r.Context())
			code = "wrong_key"
		}
		w.Header().Set("WWW-Authenticate", `Bearer realm="actr"`)
		writeCodedError(w, http.StatusUnauthorized, "unauthorized", code)
		return r, stop, false
	}
	if !access.Role.Allows(min) {
		writeCodedError(w, http.StatusForbidden, "this key may only look", "role")
		return r, stop, false
	}

	ctx := context.WithValue(r.Context(), roleContextKey{}, access.Role)
	if strings.HasSuffix(pattern, "/stream") {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		stop = cancel
		go watchLogin(ctx, cancel, s.streamRecheck, check)
	}
	return r.WithContext(ctx), stop, true
}

// watchLogin cancels an open stream once its credentials do not pass any more.
func watchLogin(ctx context.Context, cancel context.CancelFunc, every time.Duration, check func() (webauth.Access, bool)) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if _, ok := check(); !ok {
				cancel()
				return
			}
		}
	}
}

// ServeHTTP implements http.Handler with security headers and, for the API, the host, origin, login and role checks.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; object-src 'none'")
	api := strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == mcpPath
	proxied := strings.HasPrefix(r.URL.Path, serversPrefix)
	if api || proxied {
		w.Header().Set("Cache-Control", "no-store")
	}

	if !s.hostAllowed(r) {
		writeJSONError(w, http.StatusForbidden, "invalid host header")
		return
	}

	if !api && !proxied {
		s.mux.ServeHTTP(w, r)
		return
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead && !s.requireLocalOrigin(w, r) {
		return
	}
	if proxied {
		s.serveServerProxy(w, r)
		return
	}
	r, stop, ok := s.authorize(w, r)
	if !ok {
		return
	}
	defer stop()
	s.mux.ServeHTTP(w, r)
}
