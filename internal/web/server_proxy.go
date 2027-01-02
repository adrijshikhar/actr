package web

import (
	"context"
	"errors"
	"io"
	"maps"
	"mime"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/servers"
)

const serversPrefix = "/servers/"

// The time limits of one passed-on request; tests shorten them.
var (
	proxyGetTimeout = 20 * time.Second // first answer of a GET: below the 30 s after which the page asks again
	proxyTimeout    = 2 * time.Minute  // first answer of other requests, then the rest of a JSON answer
)

// serverTransport reaches the saved servers: directly, never through a proxy of the environment.
var serverTransport = &http.Transport{
	DialContext:         (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	TLSHandshakeTimeout: 5 * time.Second,
	IdleConnTimeout:     90 * time.Second,
	DisableCompression:  true,
}

// proxyFailure is the code for an answer of the other server that is not passed on.
type proxyFailure string

func (f proxyFailure) Error() string { return string(f) }

const (
	failedNoAnswer  proxyFailure = "no_answer"
	failedWrongKey  proxyFailure = "wrong_key"
	failedBadAnswer proxyFailure = "bad_answer"
)

var failureMessages = map[proxyFailure]string{
	failedNoAnswer:  "the other server does not answer",
	failedWrongKey:  "the other server does not accept the saved key",
	failedBadAnswer: "the other server sent an unexpected answer",
}

// serveServerProxy passes /servers/{name}/api/... on to a saved server.
func (s *Server) serveServerProxy(w http.ResponseWriter, r *http.Request) {
	// First, so that nothing tells a stranger which names exist.
	if _, ok := s.requireLogin(w, r); !ok {
		return
	}
	name, apiPath, rawPath, ok := splitServerPath(r.URL)
	if !ok {
		writeCodedError(w, http.StatusNotFound, "not found", "not_found")
		return
	}
	if s.cfg.ConfigDir == "" {
		writeJSONError(w, http.StatusServiceUnavailable, "no config folder")
		return
	}
	saved, err := servers.Open(s.cfg.ConfigDir).Get(name)
	if errors.Is(err, servers.ErrNoSuchServer) {
		writeCodedError(w, http.StatusNotFound, "no such server", "unknown_server")
		return
	}
	var target *url.URL
	if err == nil {
		target, err = url.Parse(saved.Address)
	}
	if err != nil {
		logger.Error("web: failed to read a saved server", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to read the saved servers; see the server log")
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go func() {
		select {
		case <-s.stopCh:
			cancel()
		case <-ctx.Done():
		}
	}()
	check, _ := s.credentials(r)
	limit, bodyLimit := proxyTimeout, proxyTimeout
	if r.Method == http.MethodGet {
		limit = proxyGetTimeout
	}
	timer := time.AfterFunc(limit, cancel)
	defer timer.Stop()

	proxy := &httputil.ReverseProxy{
		Transport:     serverTransport,
		FlushInterval: -1,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme, pr.Out.URL.Host = target.Scheme, target.Host
			pr.Out.URL.Path, pr.Out.URL.RawPath = apiPath, rawPath
			pr.Out.Host = ""
			// A new header set: the cookie, the session proof and the browser's own key stay here.
			pr.Out.Header = pickHeaders(pr.In.Header, "Accept", "Content-Type", "Last-Event-ID", "X-Actr-Web")
			pr.Out.Header.Set("Authorization", "Bearer "+saved.Key)
		},
		ModifyResponse: func(resp *http.Response) error {
			if resp.StatusCode == http.StatusUnauthorized {
				return failedWrongKey
			}
			mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
			stream := mediaType == "text/event-stream"
			if (resp.StatusCode >= 300 && resp.StatusCode < 400) || (!stream && mediaType != "application/json") {
				return failedBadAnswer
			}
			resp.Header = pickHeaders(resp.Header, "Content-Type", "Cache-Control", "Retry-After")
			if !stream {
				timer.Reset(bodyLimit)
			} else {
				timer.Stop() // a live stream has no limit
				resp.Header.Set("X-Accel-Buffering", "no")
				resp.Body = cancelledBody{ReadCloser: resp.Body, ctx: ctx}
				go watchLogin(ctx, cancel, s.streamRecheck, check)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			code := failedNoAnswer
			errors.As(err, &code)
			writeCodedError(w, http.StatusBadGateway, failureMessages[code], string(code))
		},
	}
	proxy.ServeHTTP(&proxyWriter{w: w, header: http.Header{}}, r.WithContext(ctx))
}

// splitServerPath reads the saved name and the API path, decoded and as sent.
// Only a clean path below /api/ passes; login and the saved servers belong to this machine.
func splitServerPath(u *url.URL) (name, apiPath, rawPath string, ok bool) {
	raw := u.EscapedPath()
	rest, _ := strings.CutPrefix(raw, serversPrefix)
	name, _, _ = strings.Cut(rest, "/")
	prefix := serversPrefix + name
	// The prefix must read the same decoded and as sent, so no encoded slash or letter hides in it.
	if name == "" || !strings.HasPrefix(raw, prefix+"/api/") || !strings.HasPrefix(u.Path, prefix+"/api/") {
		return "", "", "", false
	}
	trimmed := strings.TrimSuffix(u.Path, "/")
	apiPath = strings.TrimPrefix(trimmed, prefix)
	if path.Clean(u.Path) != trimmed || apiPath == "/api/login" || apiPath == "/api/logout" ||
		apiPath == "/api/servers" || strings.HasPrefix(apiPath, "/api/servers/") {
		return "", "", "", false
	}
	return name, strings.TrimPrefix(u.Path, prefix), strings.TrimPrefix(raw, prefix), true
}

// pickHeaders copies only the named headers.
func pickHeaders(from http.Header, names ...string) http.Header {
	to := http.Header{}
	for _, name := range names {
		if values := from.Values(name); len(values) > 0 {
			to[http.CanonicalHeaderKey(name)] = values
		}
	}
	return to
}

// cancelledBody ends a stream cleanly when this server cancels it.
type cancelledBody struct {
	io.ReadCloser
	ctx context.Context
}

func (b cancelledBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil && b.ctx.Err() != nil {
		err = io.EOF
	}
	return n, err
}

// proxyWriter collects the proxy's headers apart, so that early hints and trailers
// of the other server do not reach the browser.
type proxyWriter struct {
	w      http.ResponseWriter
	header http.Header
}

func (p *proxyWriter) Header() http.Header         { return p.header }
func (p *proxyWriter) Write(b []byte) (int, error) { return p.w.Write(b) }
func (p *proxyWriter) Unwrap() http.ResponseWriter { return p.w }

func (p *proxyWriter) WriteHeader(status int) {
	if status < http.StatusOK {
		return
	}
	maps.Copy(p.w.Header(), p.header)
	p.w.WriteHeader(status)
}
