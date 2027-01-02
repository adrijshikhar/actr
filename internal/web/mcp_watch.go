package web

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type watchRunInput struct {
	Run            string `json:"run" jsonschema:"full run id, or latest"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty" jsonschema:"longest wait, 30 by default, at most 50"`
}

// watchAnswer is what actr_watch_run gives: the run as it is last read.
type watchAnswer struct {
	Finished bool      `json:"finished"`
	Run      runDetail `json:"run"`
}

const (
	watchDefault = 30 * time.Second
	watchMax     = 50 * time.Second // a client gives a tool call about a minute; the answer starts only when the wait ends
)

// watchTimeout turns the asked seconds into the longest wait.
func watchTimeout(seconds int) time.Duration {
	switch {
	case seconds <= 0:
		return watchDefault
	case seconds > int(watchMax/time.Second):
		return watchMax
	}
	return time.Duration(seconds) * time.Second
}

// addWatchTool registers the tool that waits for a run.
func (s *Server) addWatchTool(srv *mcp.Server) {
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "actr_watch_run",
		Description: "Waits until the run ends, then gives the run with finished true. After the time finished is false: call again.",
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in watchRunInput) (*mcp.CallToolResult, any, error) {
		answer, err := s.watchRun(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		return nil, answer, nil
	})
}

// watchRun waits until the run is over, the time is up, the client leaves or the server stops.
func (s *Server) watchRun(ctx context.Context, in watchRunInput) (watchAnswer, error) {
	id, err := s.resolveRun(ctx, in.Run)
	if err != nil {
		return watchAnswer{}, err
	}
	timer := time.NewTimer(watchTimeout(in.TimeoutSeconds))
	defer timer.Stop()
	ticker := time.NewTicker(s.watchEvery)
	defer ticker.Stop()

	for {
		run, err := s.readRun(ctx, id)
		if err != nil {
			return watchAnswer{}, err
		}
		if !runActive(run) {
			return watchAnswer{Finished: true, Run: runAnswer(run)}, nil
		}
		select {
		case <-ticker.C:
		case <-timer.C:
			run, err := s.readRun(ctx, id)
			if err != nil {
				return watchAnswer{}, err
			}
			return watchAnswer{Finished: !runActive(run), Run: runAnswer(run)}, nil
		case <-ctx.Done():
			return watchAnswer{}, ctx.Err()
		case <-s.stopCh:
			return watchAnswer{}, errors.New("the server stopped")
		}
	}
}

// readRun reads one run through the API of the page.
func (s *Server) readRun(ctx context.Context, id string) (*history.RunRecord, error) {
	var run history.RunRecord
	if err := s.readAPI(ctx, "/api/runs/"+url.PathEscape(id), nil, &run); err != nil {
		return nil, err
	}
	return &run, nil
}

// runActive tells whether a run is still going on.
func runActive(run *history.RunRecord) bool {
	switch run.Status {
	case monitor.StatusQueued, monitor.StatusRunning, "in_progress":
		return true
	}
	return false
}
