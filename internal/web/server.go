package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/vault"
)

// Consumer-defined interfaces for loose coupling
type RunStore interface {
	GetRuns(ctx context.Context, limit, offset int, repo, status, q string) ([]*history.RunRecord, int, error)
	GetRun(ctx context.Context, id string) (*history.RunRecord, error)
	GetRunSteps(ctx context.Context, runID string) ([]*history.StepRecord, error)
	GetStepLogs(ctx context.Context, runID, stepID string) ([]string, error)
	GetRunMetrics(ctx context.Context, runID string) ([]*monitor.TelemetrySample, error)
}

type SecretManager interface {
	ListSecrets(ctx context.Context) ([]vault.SecretMetadata, error)
	SetSecret(ctx context.Context, key, val, scope string) error
	DeleteSecret(ctx context.Context, key string) error
}

type EventSubscriber interface {
	SubscribeEvents(ctx context.Context) (<-chan monitor.Event, func(), error)
}

type DaemonController interface {
	Status() (string, error)
	Start() error
	Stop() error
}

type RunnerInfo struct {
	Repo           string   `json:"repo"`
	Name           string   `json:"name"`
	Labels         []string `json:"labels"`
	MaxConcurrency int      `json:"max_concurrency"`
	ActiveSlots    int      `json:"active_slots"`
	QueuedJobs     int      `json:"queued_jobs,omitempty"`
	Status         string   `json:"status"`
}

type RunnerProvider interface {
	GetRunners(ctx context.Context) ([]RunnerInfo, error)
}

type Masker interface {
	Mask(string) string
	AddMask(string)
}

type MetricsProvider interface {
	GetCurrentMetrics(ctx context.Context) (*monitor.RunnerMetrics, error)
}

// Optional RunStore extension for persisted telemetry time-series queries.
type TelemetryHistoryStore interface {
	GetTelemetryHistory(ctx context.Context, runID string, limit int) ([]*monitor.TelemetrySample, error)
}

// Optional RunStore extension for fast aggregate status counts without listing full run rows.
type RunStatusCounter interface {
	CountRunsByStatus(ctx context.Context) (queued, running int, err error)
}

// Optional RunStore extension for bounded tail reads without loading entire large steps into memory.
type StepLogsTailer interface {
	GetStepLogsTail(ctx context.Context, runID, stepID string, maxLines int) ([]string, error)
}

// Optional RunStore extension for bounded range reads without loading entire large steps into memory.
type StepLogsRanger interface {
	GetStepLogsRange(ctx context.Context, runID, stepID string, offset, limit int) (lines []string, total int, err error)
}

// Optional extension for querying the connected daemon's uptime in seconds.
type UptimeProvider interface {
	GetUptime(ctx context.Context) (int64, error)
}

// DaemonSnapshot captures live daemon metrics, uptime, and supervisor capacity from a single monitor query.
type DaemonSnapshot struct {
	Metrics       *monitor.RunnerMetrics
	UptimeSeconds int64
	GlobalMaxJobs int
}

// Optional extension for retrieving live daemon metrics, uptime, and supervisor capacity in one RPC.
type SnapshotProvider interface {
	GetDaemonSnapshot(ctx context.Context) (*DaemonSnapshot, error)
}

// ServerConfig configures the Web Dashboard HTTP server.
type ServerConfig struct {
	Port              int
	Host              string
	AuthToken         string
	SecureCookie      bool
	DevMode           bool
	DemoMode          bool
	DevProxyURL       string
	Version           string
	ConfigDir         string
	DaemonLogPath     string // empty: the service's log file for ConfigDir
	DaemonSocket      string
	MaxConcurrentJobs int
	RunStore          RunStore
	RunnerEvents      RunnerEventStore
	SecretManager     SecretManager
	EventSubscriber   EventSubscriber
	DaemonController  DaemonController
	RunnerProvider    RunnerProvider
	MetricsProvider   MetricsProvider
	UptimeProvider    UptimeProvider
	Masker            Masker
	Storage           StorageManager
	Cache             CacheManager
	Limits            LimitsManager
	Updates           UpdateManager
}

// Server represents the web dashboard HTTP server.
type Server struct {
	cfg             ServerConfig
	mux             *http.ServeMux
	httpServer      *http.Server
	listener        net.Listener
	startTime       time.Time
	mu              sync.Mutex
	stopCh          chan struct{}
	stopOnce        sync.Once
	closed          bool
	shutdownDone    chan struct{}
	serviceStatusFn func() (string, error)
	serviceStartFn  func() error
	serviceStopFn   func() error
}

// Compile-time interface verification
var _ http.Handler = (*Server)(nil)

func acceptsGzip(ae string) bool {
	if ae == "" {
		return false
	}
	for _, part := range strings.Split(ae, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		tokens := strings.Split(part, ";")
		encoding := strings.TrimSpace(tokens[0])
		if encoding == "gzip" || encoding == "*" {
			q := 1.0
			for _, param := range tokens[1:] {
				param = strings.TrimSpace(param)
				if strings.HasPrefix(param, "q=") {
					val, err := strconv.ParseFloat(strings.TrimPrefix(param, "q="), 64)
					if err == nil {
						q = val
					}
				}
			}
			if q > 0 {
				return true
			}
		}
	}
	return false
}

// requireLocalOrigin validates that mutating requests do not originate from external cross-origin browser contexts.
func (s *Server) requireLocalOrigin(w http.ResponseWriter, r *http.Request) bool {
	// Block explicit cross-site browser requests via Fetch Metadata
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		writeJSONError(w, http.StatusForbidden, "cross-origin requests are forbidden")
		return false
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

		uHost := u.Hostname()
		if uHost != "127.0.0.1" && uHost != "localhost" && uHost != "::1" {
			writeJSONError(w, http.StatusForbidden, "cross-origin requests are forbidden")
			return false
		}

		if s.cfg.DevMode && (u.Port() == "5174" || u.Port() == "5173") {
			return true
		}
		if s.cfg.DevProxyURL != "" {
			if pu, err := url.Parse(s.cfg.DevProxyURL); err == nil && strings.EqualFold(pu.Host, u.Host) {
				return true
			}
		}

		writeJSONError(w, http.StatusForbidden, "cross-origin requests are forbidden")
		return false
	}
	return true
}

// NewServer initializes and routes a new web dashboard Server.
func NewServer(cfg ServerConfig) *Server {
	if cfg.Host == "" {
		cfg.Host = "127.0.0.1"
	}

	if cfg.DaemonLogPath == "" && cfg.ConfigDir != "" {
		cfg.DaemonLogPath = service.DaemonLogPath(cfg.ConfigDir)
	}

	s := &Server{
		cfg:             cfg,
		mux:             http.NewServeMux(),
		startTime:       time.Now(),
		stopCh:          make(chan struct{}),
		shutdownDone:    make(chan struct{}),
		serviceStatusFn: service.Status,
		serviceStartFn:  service.Start,
		serviceStopFn:   service.Stop,
	}

	s.routes()
	return s
}

// WithCacheManager attaches or replaces the CacheManager used by /api/cache routes.
func (s *Server) WithCacheManager(cm CacheManager) *Server {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.Cache = cm
	return s
}

// routes sets up API endpoints and static SPA / dev proxy routing.
func (s *Server) routes() {
	// Minimal unauthenticated liveness probe (no sensitive data)
	s.mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	// Status API endpoint
	s.mux.HandleFunc("GET /api/status", s.handleStatus)

	// Runners and Run history API endpoints
	s.mux.HandleFunc("GET /api/runners", s.handleRunners)
	s.mux.HandleFunc("GET /api/runner-events", s.handleRunnerEvents)
	s.mux.HandleFunc("GET /api/runner-events/stream", s.handleRunnerEventStream)
	s.mux.HandleFunc("GET /api/daemon-log", s.handleDaemonLog)
	s.mux.HandleFunc("GET /api/daemon-log/stream", s.handleDaemonLogStream)
	s.mux.HandleFunc("GET /api/runs", s.handleRuns)
	s.mux.HandleFunc("GET /api/runs/{id}", s.handleRunDetail)
	s.mux.HandleFunc("GET /api/runs/{id}/logs", s.handleRunLogs)
	s.mux.HandleFunc("GET /api/runs/{id}/logs/stream", s.handleRunLogsStream)
	s.mux.HandleFunc("GET /api/runs/{id}/metrics", s.handleRunMetrics)

	// Live Metrics API endpoints
	s.mux.HandleFunc("GET /api/metrics/current", s.handleMetricsCurrent)
	s.mux.HandleFunc("GET /api/metrics/stream", s.handleMetricsStream)
	s.mux.HandleFunc("GET /api/metrics/history", s.handleMetricsHistory)

	// Secrets Vault API endpoints
	s.mux.HandleFunc("GET /api/secrets", s.handleSecretsList)
	s.mux.HandleFunc("POST /api/secrets", s.handleSecretSet)
	s.mux.HandleFunc("DELETE /api/secrets/{key}", s.handleSecretDelete)

	// OS Service API endpoints
	s.mux.HandleFunc("GET /api/service", s.handleServiceStatus)
	s.mux.HandleFunc("POST /api/service/start", s.handleServiceStart)
	s.mux.HandleFunc("POST /api/service/stop", s.handleServiceStop)

	// Settings: storage, cache, history limits and updates
	s.mux.HandleFunc("GET /api/storage", s.handleStorage)
	s.mux.HandleFunc("POST /api/storage/cleanup", s.handleStorageCleanUp)
	s.mux.HandleFunc("GET /api/cache", s.handleCacheStatus)
	s.mux.HandleFunc("POST /api/cache/clean", s.handleCacheClean)
	s.mux.HandleFunc("GET /api/storage/limits", s.handleLimits)
	s.mux.HandleFunc("GET /api/storage/limits/preview", s.handleLimitsPreview)
	s.mux.HandleFunc("PUT /api/storage/limits", s.handleLimitsSave)
	s.mux.HandleFunc("GET /api/update", s.handleUpdate)
	s.mux.HandleFunc("POST /api/update/check", s.handleUpdateCheck)
	s.mux.HandleFunc("POST /api/update/install", s.handleUpdateInstall)
	s.mux.HandleFunc("DELETE /api/update/install", s.handleUpdateCancel)
	s.mux.HandleFunc("PUT /api/update/policy", s.handleUpdatePolicy)

	// Catch-all API 404 to ensure API routes never return HTML SPA fallback
	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSONError(w, http.StatusNotFound, "api endpoint not found")
	})

	// Dev proxy vs Embedded SPA routing
	proxyURL := s.cfg.DevProxyURL
	if proxyURL == "" {
		proxyURL = os.Getenv("ACTR_DEV_PROXY_URL")
	}
	if proxyURL == "" && s.cfg.DevMode {
		proxyURL = "http://127.0.0.1:5174"
	}

	if proxyURL != "" {
		if target, err := url.Parse(proxyURL); err == nil {
			targetHost := target.Hostname()
			if (target.Scheme == "http" || target.Scheme == "https") &&
				(targetHost == "127.0.0.1" || targetHost == "localhost" || targetHost == "::1") {
				proxy := &httputil.ReverseProxy{
					Rewrite: func(pr *httputil.ProxyRequest) {
						pr.SetURL(target)
						pr.Out.Host = pr.In.Host
					},
					Transport: &http.Transport{
						DialContext: (&net.Dialer{
							Timeout:   5 * time.Second,
							KeepAlive: 30 * time.Second,
						}).DialContext,
						ResponseHeaderTimeout: 10 * time.Second,
					},
					ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
						writeJSONError(w, http.StatusBadGateway, "dev proxy error")
					},
				}
				s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
					// Don't proxy API routes
					if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
						writeJSONError(w, http.StatusNotFound, "api endpoint not found")
						return
					}
					proxy.ServeHTTP(w, r)
				})
				return
			}
		}
	}

	// Embedded static SPA fallback routing
	subFS, err := fs.Sub(distFS, "dist")
	if err != nil {
		s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "embedded dist not found", http.StatusInternalServerError)
		})
		return
	}

	var indexHTMLGz []byte
	var indexHTMLRaw []byte

	if gzData, err := fs.ReadFile(subFS, "index.html.gz"); err == nil {
		indexHTMLGz = gzData
		gr, err := gzip.NewReader(bytes.NewReader(gzData))
		if err == nil {
			indexHTMLRaw, _ = io.ReadAll(gr)
			_ = gr.Close()
		}
	} else if rawData, err := fs.ReadFile(subFS, "index.html"); err == nil {
		indexHTMLRaw = rawData
		var buf bytes.Buffer
		gw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		_, _ = gw.Write(rawData)
		_ = gw.Close()
		indexHTMLGz = buf.Bytes()
	}

	if len(indexHTMLRaw) == 0 && len(indexHTMLGz) == 0 {
		s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "index.html not found", http.StatusInternalServerError)
		})
		return
	}

	serveIndex := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Vary", "Accept-Encoding")
		if acceptsGzip(r.Header.Get("Accept-Encoding")) && len(indexHTMLGz) > 0 {
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(indexHTMLGz)
		} else {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(indexHTMLRaw)
		}
	}

	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api" {
			writeJSONError(w, http.StatusNotFound, "api endpoint not found")
			return
		}

		cleanPath := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if cleanPath == "" || cleanPath == "." || cleanPath == "index.html" {
			serveIndex(w, r)
			return
		}

		// Reject directory listing requests (e.g. /assets or /assets/)
		if cleanPath == "assets" {
			writeJSONError(w, http.StatusNotFound, "not found")
			return
		}

		// Check if requested file exists in embedded dist (try .gz first, then uncompressed)
		var gzBytes []byte
		var rawBytes []byte

		if data, err := fs.ReadFile(subFS, cleanPath+".gz"); err == nil {
			gzBytes = data
		} else if f, err := subFS.Open(cleanPath); err == nil {
			stat, sErr := f.Stat()
			if sErr == nil && stat.IsDir() {
				_ = f.Close()
				writeJSONError(w, http.StatusNotFound, "not found")
				return
			}
			data, rErr := io.ReadAll(f)
			_ = f.Close()
			if rErr == nil {
				rawBytes = data
			}
		}

		if len(gzBytes) > 0 {
			ext := path.Ext(cleanPath)
			mimeType := mime.TypeByExtension(ext)
			if mimeType == "" {
				switch ext {
				case ".js":
					mimeType = "application/javascript; charset=utf-8"
				case ".css":
					mimeType = "text/css; charset=utf-8"
				case ".html":
					mimeType = "text/html; charset=utf-8"
				case ".svg":
					mimeType = "image/svg+xml"
				case ".json":
					mimeType = "application/json"
				default:
					mimeType = "application/octet-stream"
				}
			}

			w.Header().Set("Content-Type", mimeType)
			w.Header().Set("Vary", "Accept-Encoding")

			if acceptsGzip(r.Header.Get("Accept-Encoding")) {
				w.Header().Set("Content-Encoding", "gzip")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(gzBytes)
				return
			}

			// Client does not accept gzip: decompress on the fly
			gr, err := gzip.NewReader(bytes.NewReader(gzBytes))
			if err != nil {
				http.Error(w, "decompression error", http.StatusInternalServerError)
				return
			}
			decompressed, err := io.ReadAll(gr)
			_ = gr.Close()
			if err != nil {
				http.Error(w, "decompression error", http.StatusInternalServerError)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(decompressed)
			return
		}

		if rawBytes != nil {
			ext := path.Ext(cleanPath)
			mimeType := mime.TypeByExtension(ext)
			if mimeType != "" {
				w.Header().Set("Content-Type", mimeType)
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(rawBytes)
			return
		}

		// File not found. If under /assets/, reject with 404 rather than SPA fallback
		if strings.HasPrefix(cleanPath, "assets/") {
			writeJSONError(w, http.StatusNotFound, "asset not found")
			return
		}

		// Fallback to index.html for client-side SPA routing
		serveIndex(w, r)
	})
}

const authCookieName = "actr_token"

func (s *Server) isTokenValid(candidate string) bool {
	if s.cfg.AuthToken == "" || candidate == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(s.cfg.AuthToken)) == 1
}

func (s *Server) requestHasValidAuth(r *http.Request) bool {
	if auth := r.Header.Get("Authorization"); auth != "" {
		if token, ok := strings.CutPrefix(auth, "Bearer "); ok && s.isTokenValid(strings.TrimSpace(token)) {
			return true
		}
	}
	if c, err := r.Cookie(authCookieName); err == nil && s.isTokenValid(c.Value) {
		return true
	}
	return false
}

func containsBackslashOrControl(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' || c < 0x20 || c == 0x7f {
			return true
		}
	}
	return false
}

// ServeHTTP implements http.Handler with host validation, optional bearer/cookie auth, and security headers.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; font-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; object-src 'none'")
	if strings.HasPrefix(r.URL.Path, "/api/") {
		w.Header().Set("Cache-Control", "no-store")
	}

	if s.cfg.Host == "" || s.cfg.Host == "127.0.0.1" || s.cfg.Host == "localhost" || s.cfg.Host == "::1" {
		reqHost := r.Host
		if h, _, err := net.SplitHostPort(reqHost); err == nil {
			reqHost = h
		}
		reqHost = strings.Trim(reqHost, "[]")
		if reqHost != "127.0.0.1" && reqHost != "localhost" && reqHost != "::1" {
			writeJSONError(w, http.StatusForbidden, "invalid host header")
			return
		}
	}

	if s.cfg.AuthToken != "" {
		// Exchange ?token=... on browser GET navigations for an HttpOnly SameSite=Strict cookie
		// and redirect to strip the secret from browser history and Referer headers.
		if !strings.HasPrefix(r.URL.Path, "/api/") && r.Method == http.MethodGet {
			if qToken := r.URL.Query().Get("token"); qToken != "" && s.isTokenValid(qToken) {
				http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure is enforced when TLS is active or SecureCookie is enabled
					Name:     authCookieName,
					Value:    s.cfg.AuthToken,
					Path:     "/",
					HttpOnly: true,
					SameSite: http.SameSiteStrictMode,
					Secure:   s.cfg.SecureCookie || r.TLS != nil,
				})
				q := r.URL.Query()
				q.Del("token")
				// Prevent protocol-relative, backslash, and control-character open redirects.
				target := "/"
				if !containsBackslashOrControl(r.URL.Path) {
					cleaned := path.Clean("/" + strings.TrimLeft(r.URL.Path, "/"))
					if strings.HasPrefix(cleaned, "/") && !strings.HasPrefix(cleaned, "//") && !containsBackslashOrControl(cleaned) {
						target = cleaned
					}
				}
				if encoded := q.Encode(); encoded != "" {
					target += "?" + encoded
				}
				http.Redirect(w, r, target, http.StatusFound) // #nosec G710 -- target is restricted to a single-slash same-origin path above
				return
			}
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && r.URL.Path != "/api/health" && !s.requestHasValidAuth(r) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="actr"`)
			writeJSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
	}

	s.mux.ServeHTTP(w, r)
}

// Start binds to the configured host:port and begins serving HTTP requests.
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errors.New("server is stopped")
	}
	if s.httpServer != nil {
		s.mu.Unlock()
		return errors.New("server already started")
	}

	addr := fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)
	var lc net.ListenConfig
	l, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		s.mu.Unlock()
		return fmt.Errorf("failed to listen on %s: %w", addr, err)
	}
	s.listener = l

	s.httpServer = &http.Server{
		Addr:              l.Addr().String(),
		Handler:           s,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	s.mu.Unlock()

	if ctx != nil {
		go func() {
			select {
			case <-ctx.Done():
				_ = s.Stop()
			case <-s.stopCh:
			}
		}()
	}

	go func() {
		_ = s.httpServer.Serve(l)
	}()

	return nil
}

// Stop gracefully shuts down the HTTP server.
func (s *Server) Stop() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		<-s.shutdownDone
		return nil
	}
	s.closed = true
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
	httpServer := s.httpServer
	s.mu.Unlock()

	defer close(s.shutdownDone)

	if httpServer != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := httpServer.Shutdown(ctx)
		if errors.Is(err, context.DeadlineExceeded) {
			// Shutdown also waits for connections that a browser opened and never used.
			return httpServer.Close()
		}
		return err
	}
	return nil
}

// Addr returns the network address the server is listening on or configured for.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return fmt.Sprintf("%s:%d", s.cfg.Host, s.cfg.Port)
}

// Uniform JSON response helpers
func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if data != nil {
		_ = json.NewEncoder(w).Encode(data)
	}
}

type errorResponse struct {
	Error string `json:"error"`
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, errorResponse{Error: msg})
}
