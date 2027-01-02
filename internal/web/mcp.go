package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const mcpPath = "/mcp"

// mcpRoutes serves the tools for agents. Every request stands alone, so a revoked key stops at the next call.
func (s *Server) mcpRoutes() {
	srv := mcp.NewServer(&mcp.Implementation{Name: "actr", Version: s.cfg.Version}, &mcp.ServerOptions{
		// The tools never change. Without this the SDK offers a subscription to changes: a stream
		// that outlives a revoked key and holds up the stop of the server.
		Capabilities: &mcp.ServerCapabilities{Tools: &mcp.ToolCapabilities{}},
	})
	s.addLookTools(srv)
	s.addLogsTool(srv)
	s.addWatchTool(srv)

	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
		// The server's own host check takes its place; it would refuse an HTTPS proxy on this machine.
		DisableLocalhostProtection:   true,
		PropagateRequestCancellation: true,
	})
	s.handle(mcpPath, webauth.Observer, handler.ServeHTTP)

	// Not the web page: an agent without a key asks there how to log in.
	notFound := func(w http.ResponseWriter, _ *http.Request) { writeJSONError(w, http.StatusNotFound, "not found") }
	s.mux.HandleFunc(mcpPath+"/", notFound)
	s.mux.HandleFunc("/.well-known/", notFound)
}

// apiAnswer keeps the answer of an API handler that is called inside the process.
type apiAnswer struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (a *apiAnswer) Header() http.Header         { return a.header }
func (a *apiAnswer) WriteHeader(status int)      { a.status = status }
func (a *apiAnswer) Write(p []byte) (int, error) { return a.body.Write(p) }

// readAPI answers a tool from the API of the page, limited to what an observer may read.
// A run id goes into path with url.PathEscape.
func (s *Server) readAPI(ctx context.Context, path string, query url.Values, out any) error {
	ctx = context.WithValue(ctx, roleContextKey{}, webauth.Observer)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if err != nil {
		return fmt.Errorf("build API request: %w", err)
	}
	req.URL.RawQuery = query.Encode()

	_, pattern := s.mux.Handler(req)
	if s.roles[pattern] != webauth.Observer || !strings.HasPrefix(pattern, "GET ") || strings.HasSuffix(pattern, "/stream") {
		return fmt.Errorf("%s is not allowed for a tool", path)
	}

	answer := &apiAnswer{header: http.Header{}, status: http.StatusOK}
	s.mux.ServeHTTP(answer, req) // only this sets the path values
	if answer.status != http.StatusOK {
		var failed errorResponse
		if err := json.Unmarshal(answer.body.Bytes(), &failed); err != nil || failed.Error == "" {
			return errors.New(http.StatusText(answer.status))
		}
		return errors.New(failed.Error)
	}
	if err := json.Unmarshal(answer.body.Bytes(), out); err != nil {
		return fmt.Errorf("read the answer of %s: %w", path, err)
	}
	return nil
}

// resolveRun checks a full run id, or turns "latest" into the id of the newest run.
func (s *Server) resolveRun(ctx context.Context, run string) (string, error) {
	switch run {
	case "latest":
		var list RunsListResponse
		if err := s.readAPI(ctx, "/api/runs", url.Values{"limit": {"1"}}, &list); err != nil {
			return "", err
		}
		if len(list.Runs) == 0 {
			return "", errors.New("no runs yet")
		}
		return list.Runs[0].ID, nil
	case "", ".", "..": // not a path segment: the router would answer with a redirect
		return "", errors.New("run not found")
	}
	var found history.RunRecord
	if err := s.readAPI(ctx, "/api/runs/"+url.PathEscape(run), nil, &found); err != nil {
		return "", err
	}
	return found.ID, nil
}
