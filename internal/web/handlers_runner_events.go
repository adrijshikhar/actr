package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/logger"
)

type RunnerEventStore interface {
	ListRunnerEvents(context.Context, history.RunnerEventQuery) (history.RunnerEventPage, error)
	RunnerEventCursor(context.Context) (int64, error)
	RunnerEventsSince(context.Context, history.RunnerEventQuery, int64) ([]history.RunnerEventChange, error)
}

func runnerEventNumber(params url.Values, name string, fallback, minimum, maximum int64) (int64, error) {
	values, present := params[name]
	if !present {
		return fallback, nil
	}
	if len(values) == 1 {
		if number, err := strconv.ParseInt(values[0], 10, 64); err == nil && number >= minimum && number <= maximum {
			return number, nil
		}
	}
	return 0, fmt.Errorf("invalid %s", name)
}

func validEventLevel(level string) bool {
	return level == "" || level == "info" || level == "warning" || level == "error"
}

func runnerEventQuery(params url.Values) (history.RunnerEventQuery, error) {
	const maxID = 1<<63 - 1
	limit, err := runnerEventNumber(params, "limit", 150, 1, 500)
	if err != nil {
		return history.RunnerEventQuery{}, err
	}
	before, err := runnerEventNumber(params, "before", 0, 1, maxID)
	if err != nil {
		return history.RunnerEventQuery{}, err
	}
	after, err := runnerEventNumber(params, "after", 0, 1, maxID)
	if err != nil {
		return history.RunnerEventQuery{}, err
	}
	if before != 0 && after != 0 {
		return history.RunnerEventQuery{}, fmt.Errorf("choose either before or after")
	}
	level := params.Get("level")
	if !validEventLevel(level) {
		return history.RunnerEventQuery{}, fmt.Errorf("invalid level")
	}
	return history.RunnerEventQuery{
		Before: before, After: after, Runner: params.Get("runner"), Level: level,
		Search: params.Get("q"), Limit: int(limit),
	}, nil
}

func requestRunnerEventQuery(r *http.Request) (history.RunnerEventQuery, error) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return history.RunnerEventQuery{}, fmt.Errorf("invalid query")
	}
	return runnerEventQuery(params)
}

func (s *Server) handleRunnerEvents(w http.ResponseWriter, r *http.Request) {
	if !s.requireLocalOrigin(w, r) {
		return
	}
	query, err := requestRunnerEventQuery(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.cfg.RunnerEvents == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "runner event store not configured")
		return
	}
	page, err := s.cfg.RunnerEvents.ListRunnerEvents(r.Context(), query)
	if err != nil {
		logger.Error("web: failed to list runner events", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to list runner events")
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handleRunnerEventStream(w http.ResponseWriter, r *http.Request) {
	if !s.requireLocalOrigin(w, r) {
		return
	}
	query, err := requestRunnerEventQuery(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok || s.cfg.RunnerEvents == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "runner event streaming unavailable")
		return
	}
	cursor, err := runnerEventStreamCursor(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if cursor < 0 {
		cursor, err = s.cfg.RunnerEvents.RunnerEventCursor(r.Context())
		if err != nil {
			logger.Error("web: failed to open runner event stream", "error", err)
			writeJSONError(w, http.StatusInternalServerError, "failed to open runner event stream")
			return
		}
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	flusher.Flush()
	s.streamRunnerEvents(w, r.Context(), flusher, query, cursor)
}

func runnerEventStreamCursor(r *http.Request) (int64, error) {
	if header := r.Header.Get("Last-Event-ID"); header != "" {
		cursor, err := strconv.ParseInt(header, 10, 64)
		if err != nil || cursor < 0 {
			return -1, fmt.Errorf("invalid Last-Event-ID")
		}
		return cursor, nil
	}
	return runnerEventNumber(r.URL.Query(), "cursor", -1, 0, 1<<63-1)
}

func (s *Server) streamRunnerEvents(w http.ResponseWriter, ctx context.Context, flusher http.Flusher, query history.RunnerEventQuery, cursor int64) {
	poll := time.NewTicker(500 * time.Millisecond)
	defer poll.Stop()
	heartbeat := time.NewTicker(sseHeartbeatInterval)
	defer heartbeat.Stop()
	for {
		nextCursor, full, err := s.writeRunnerEventChanges(w, ctx, flusher, query, cursor)
		if err != nil {
			if ctx.Err() == nil {
				logger.Warn("web: runner event stream failed", "error", err)
			}
			return
		}
		cursor = nextCursor
		if full && ctx.Err() == nil {
			select {
			case <-s.stopCh:
				return
			default:
				continue
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-s.stopCh:
			return
		case <-heartbeat.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-poll.C:
		}
	}
}

func (s *Server) writeRunnerEventChanges(w http.ResponseWriter, ctx context.Context, flusher http.Flusher, query history.RunnerEventQuery, cursor int64) (int64, bool, error) {
	latest, err := s.cfg.RunnerEvents.RunnerEventCursor(ctx)
	if err != nil || latest <= cursor {
		return cursor, false, err
	}
	changes, err := s.cfg.RunnerEvents.RunnerEventsSince(ctx, query, cursor)
	if err != nil {
		return cursor, false, err
	}
	for _, change := range changes {
		data, err := json.Marshal(change.RunnerEvent)
		if err != nil {
			return cursor, false, err
		}
		if _, err := fmt.Fprintf(w, "id: %d\nevent: runner-event\ndata: %s\n\n", change.Cursor, data); err != nil {
			return cursor, false, err
		}
		cursor = change.Cursor
	}
	if len(changes) > 0 {
		flusher.Flush()
	}
	if len(changes) == history.RunnerEventStreamBatch {
		return cursor, true, nil
	}
	// Nonmatching revisions only need to be scanned once per connection.
	return max(cursor, latest), false, nil
}
