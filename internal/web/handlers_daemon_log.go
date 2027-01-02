package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/adrijshikhar/actr/internal/daemonlog"
	"github.com/adrijshikhar/actr/internal/logger"
)

func (s *Server) daemonLogQuery(r *http.Request) (daemonlog.Query, error) {
	params, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return daemonlog.Query{}, fmt.Errorf("invalid query")
	}
	const maxID = 1<<63 - 1
	var limit, before, after int64
	for _, number := range []struct {
		target                     *int64
		name                       string
		fallback, minimum, maximum int64
	}{{&limit, "limit", 150, 1, 500}, {&before, "before", 0, 1, maxID}, {&after, "after", 0, 1, maxID}} {
		*number.target, err = runnerEventNumber(params, number.name, number.fallback, number.minimum, number.maximum)
		if err != nil {
			return daemonlog.Query{}, err
		}
	}
	if before != 0 && after != 0 {
		return daemonlog.Query{}, fmt.Errorf("choose either before or after")
	}
	level := params.Get("level")
	if !validEventLevel(level) {
		return daemonlog.Query{}, fmt.Errorf("invalid level")
	}
	query := daemonlog.Query{Before: before, After: after, Level: level, Search: params.Get("q"), Limit: int(limit)}
	if s.cfg.Masker != nil {
		query.Mask = s.cfg.Masker.Mask
	}
	return query, nil
}

func (s *Server) handleDaemonLog(w http.ResponseWriter, r *http.Request) {
	if !s.requireLocalOrigin(w, r) {
		return
	}
	query, err := s.daemonLogQuery(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	page, err := daemonlog.Read(r.Context(), s.cfg.DaemonLogPath, query)
	if err != nil {
		if r.Context().Err() == nil {
			logger.Error("web: failed to read daemon log", "error", err)
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to read daemon log")
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// daemonLogStreamCursor returns -1 for "from the end".
func daemonLogStreamCursor(r *http.Request) (int64, error) {
	if header := r.Header.Get("Last-Event-ID"); header != "" {
		cursor, err := strconv.ParseInt(header, 10, 64)
		if err != nil || cursor < 1 {
			return -1, fmt.Errorf("invalid Last-Event-ID")
		}
		return cursor, nil
	}
	return runnerEventNumber(r.URL.Query(), "cursor", -1, 1, 1<<63-1)
}

func (s *Server) handleDaemonLogStream(w http.ResponseWriter, r *http.Request) {
	if !s.requireLocalOrigin(w, r) {
		return
	}
	query, err := s.daemonLogQuery(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	cursor, err := daemonLogStreamCursor(r)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusServiceUnavailable, "daemon log streaming unavailable")
		return
	}
	follower, reset, err := daemonlog.Follow(r.Context(), s.cfg.DaemonLogPath, cursor, query)
	if err != nil {
		logger.Error("web: failed to open daemon log stream", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to open daemon log stream")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	if _, err := fmt.Fprint(w, ": connected\n\n"); err != nil {
		return
	}
	if reset && writeDaemonLogReset(w, follower.Cursor()) != nil {
		return
	}
	flusher.Flush()
	s.streamDaemonLog(w, r.Context(), flusher, follower)
}

func writeDaemonLogReset(w http.ResponseWriter, cursor int64) error {
	_, err := fmt.Fprintf(w, "id: %d\nevent: reset\ndata: {}\n\n", cursor)
	return err
}

func (s *Server) streamDaemonLog(w http.ResponseWriter, ctx context.Context, flusher http.Flusher, follower *daemonlog.Follower) {
	poll := time.NewTicker(500 * time.Millisecond)
	defer poll.Stop()
	heartbeat := time.NewTicker(sseHeartbeatInterval)
	defer heartbeat.Stop()
	for {
		more, err := writeDaemonLogChanges(w, ctx, flusher, follower)
		if err != nil {
			if ctx.Err() == nil {
				logger.Warn("web: daemon log stream failed", "error", err)
			}
			return
		}
		if more && ctx.Err() == nil {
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

func writeDaemonLogChanges(w http.ResponseWriter, ctx context.Context, flusher http.Flusher, follower *daemonlog.Follower) (bool, error) {
	changes, reset, more, err := follower.Poll(ctx)
	if err != nil {
		return false, err
	}
	if reset {
		if err := writeDaemonLogReset(w, 1); err != nil {
			return false, err
		}
	}
	for _, change := range changes {
		data, err := json.Marshal(change.Entry)
		if err != nil {
			return false, err
		}
		if _, err := fmt.Fprintf(w, "id: %d\nevent: daemon-log\ndata: %s\n\n", change.Cursor, data); err != nil {
			return false, err
		}
	}
	if reset || len(changes) > 0 {
		flusher.Flush()
	}
	return more, nil
}
