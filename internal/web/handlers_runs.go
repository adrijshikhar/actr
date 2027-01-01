package web

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/logger"
)

const (
	defaultRunLogMaxLines = 5000
	hardMaxRunLogLines    = 20000
)

// RunsListResponse is the response payload for GET /api/runs.
type RunsListResponse struct {
	Runs   []*history.RunRecord `json:"runs"`
	Total  int                  `json:"total"`
	Limit  int                  `json:"limit"`
	Offset int                  `json:"offset"`
}

// LogsResponse is the response payload for GET /api/runs/{id}/logs.
type LogsResponse struct {
	Logs      []string `json:"logs"`
	Truncated bool     `json:"truncated,omitempty"`
}

// handleRuns returns a paginated and filtered list of runs.
func (s *Server) handleRuns(w http.ResponseWriter, r *http.Request) {
	if s.cfg.RunStore == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "run store not configured")
		return
	}

	limit := 25
	if lStr := r.URL.Query().Get("limit"); lStr != "" {
		if parsed, err := strconv.Atoi(lStr); err == nil {
			limit = parsed
		}
	}
	if limit < 1 {
		limit = 1
	} else if limit > 100 {
		limit = 100
	}

	offset := 0
	if oStr := r.URL.Query().Get("offset"); oStr != "" {
		if parsed, err := strconv.Atoi(oStr); err == nil {
			offset = parsed
		}
	}
	if offset < 0 {
		offset = 0
	}

	repo := r.URL.Query().Get("repo")
	status := r.URL.Query().Get("status")
	q := r.URL.Query().Get("q")

	runs, total, err := s.cfg.RunStore.GetRuns(r.Context(), limit, offset, repo, status, q)
	if err != nil {
		logger.Error("web: failed to list runs", "error", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to list runs")
		return
	}

	if runs == nil {
		runs = []*history.RunRecord{}
	}

	writeJSON(w, http.StatusOK, RunsListResponse{
		Runs:   runs,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	})
}

// handleRunDetail returns detailed metadata and steps for a single run.
func (s *Server) handleRunDetail(w http.ResponseWriter, r *http.Request) {
	if s.cfg.RunStore == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "run store not configured")
		return
	}

	id := r.PathValue("id")
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "missing run id")
		return
	}

	run, err := s.cfg.RunStore.GetRun(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, history.ErrRunNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			writeJSONError(w, http.StatusNotFound, "run not found")
			return
		}
		logger.Error("web: failed to get run", "run_id", id, "error", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to get run")
		return
	}
	if run == nil {
		writeJSONError(w, http.StatusNotFound, "run not found")
		return
	}

	steps := run.Steps
	if len(steps) == 0 {
		if fetched, err := s.cfg.RunStore.GetRunSteps(r.Context(), id); err == nil && fetched != nil {
			steps = fetched
		}
	}
	if steps == nil {
		steps = []*history.StepRecord{}
	}

	runCopy := *run
	runCopy.Steps = steps

	writeJSON(w, http.StatusOK, &runCopy)
}

// handleRunLogs returns raw or step-filtered logs for a run, with secrets masked.
func (s *Server) handleRunLogs(w http.ResponseWriter, r *http.Request) {
	if s.cfg.RunStore == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "run store not configured")
		return
	}

	id := r.PathValue("id")
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "missing run id")
		return
	}

	run, err := s.cfg.RunStore.GetRun(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, history.ErrRunNotFound) || strings.Contains(strings.ToLower(err.Error()), "not found") {
			writeJSONError(w, http.StatusNotFound, "run not found")
			return
		}
		logger.Error("web: failed to get run for logs", "run_id", id, "error", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to get run")
		return
	}
	if run == nil {
		writeJSONError(w, http.StatusNotFound, "run not found")
		return
	}

	stepID := r.URL.Query().Get("step_id")
	var rawLogs []string
	var truncated bool

	if stepID != "" {
		lines, err := s.cfg.RunStore.GetStepLogs(r.Context(), id, stepID)
		if err != nil {
			logger.Error("web: failed to get step logs", "run_id", id, "step_id", stepID, "error", err)
			writeJSONError(w, http.StatusInternalServerError, "failed to get step logs")
			return
		}
		rawLogs = lines
	} else {
		maxLines := defaultRunLogMaxLines
		if mStr := r.URL.Query().Get("max_lines"); mStr != "" {
			if parsed, err := strconv.Atoi(mStr); err == nil && parsed > 0 {
				maxLines = parsed
			}
		}
		if maxLines > hardMaxRunLogLines {
			maxLines = hardMaxRunLogLines
		}

		offset := 0
		if oStr := r.URL.Query().Get("offset"); oStr != "" {
			if parsed, err := strconv.Atoi(oStr); err == nil && parsed > 0 {
				offset = parsed
			}
		}

		tailParam := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("tail")))
		tail := tailParam == "true" || tailParam == "1"

		// Aggregate logs across all steps with bounded memory
		steps := run.Steps
		if len(steps) == 0 {
			var err error
			steps, err = s.cfg.RunStore.GetRunSteps(r.Context(), id)
			if err != nil {
				logger.Error("web: failed to get run steps", "run_id", id, "error", err)
				writeJSONError(w, http.StatusInternalServerError, "failed to get run steps")
				return
			}
		}

		if tail {
			rawLogs, truncated, err = s.collectRunLogsTail(r.Context(), id, steps, maxLines)
		} else {
			rawLogs, truncated, err = s.collectRunLogsRange(r.Context(), id, steps, offset, maxLines)
		}
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to get step logs")
			return
		}
	}

	if rawLogs == nil {
		rawLogs = []string{}
	}

	logs := make([]string, len(rawLogs))
	if s.cfg.Masker != nil {
		for i, line := range rawLogs {
			logs[i] = s.cfg.Masker.Mask(line)
		}
	} else {
		copy(logs, rawLogs)
	}

	writeJSON(w, http.StatusOK, LogsResponse{
		Logs:      logs,
		Truncated: truncated,
	})
}

func (s *Server) collectRunLogsTail(ctx context.Context, id string, steps []*history.StepRecord, maxLines int) ([]string, bool, error) {
	tailer, hasTailer := s.cfg.RunStore.(StepLogsTailer)
	remaining := maxLines
	chunks := make([][]string, 0, len(steps))
	truncated := false

	for i := len(steps) - 1; i >= 0; i-- {
		st := steps[i]
		if st == nil {
			continue
		}
		if hasTailer {
			if remaining == 0 {
				probe, err := tailer.GetStepLogsTail(ctx, id, st.ID, 1)
				if err != nil {
					logger.Error("web: failed to probe step logs tail", "run_id", id, "step_id", st.ID, "error", err)
					return nil, false, err
				}
				if len(probe) > 0 {
					truncated = true
					break
				}
				continue
			}
			lines, err := tailer.GetStepLogsTail(ctx, id, st.ID, remaining+1)
			if err != nil {
				logger.Error("web: failed to get step logs tail", "run_id", id, "step_id", st.ID, "error", err)
				return nil, false, err
			}
			if len(lines) == 0 {
				continue
			}
			if len(lines) > remaining {
				truncated = true
				chunks = append(chunks, lines[len(lines)-remaining:])
				break
			}
			chunks = append(chunks, lines)
			remaining -= len(lines)
			continue
		}

		lines, err := s.cfg.RunStore.GetStepLogs(ctx, id, st.ID)
		if err != nil {
			logger.Error("web: failed to get step logs", "run_id", id, "step_id", st.ID, "error", err)
			return nil, false, err
		}
		if len(lines) == 0 {
			continue
		}
		if remaining == 0 {
			truncated = true
			break
		}
		if len(lines) > remaining {
			truncated = true
			chunks = append(chunks, lines[len(lines)-remaining:])
			break
		}
		chunks = append(chunks, lines)
		remaining -= len(lines)
	}

	totalLines := 0
	for _, ch := range chunks {
		totalLines += len(ch)
	}
	rawLogs := make([]string, 0, totalLines)
	for i := len(chunks) - 1; i >= 0; i-- {
		rawLogs = append(rawLogs, chunks[i]...)
	}
	return rawLogs, truncated, nil
}

func (s *Server) collectRunLogsRange(ctx context.Context, id string, steps []*history.StepRecord, offset, maxLines int) ([]string, bool, error) {
	ranger, hasRanger := s.cfg.RunStore.(StepLogsRanger)
	seen := 0
	var rawLogs []string
	truncated := false

	for _, st := range steps {
		if st == nil {
			continue
		}
		if hasRanger {
			stepOffset := 0
			if seen < offset {
				stepOffset = offset - seen
			}
			need := maxLines - len(rawLogs)
			queryLimit := need + 1
			if need == 0 {
				queryLimit = 1
			}
			lines, total, err := ranger.GetStepLogsRange(ctx, id, st.ID, stepOffset, queryLimit)
			if err != nil {
				logger.Error("web: failed to get step logs range", "run_id", id, "step_id", st.ID, "error", err)
				return nil, false, err
			}
			if total == 0 {
				continue
			}
			if seen+total <= offset {
				seen += total
				continue
			}
			if need == 0 {
				if len(lines) > 0 {
					truncated = true
					break
				}
				seen += total
				continue
			}
			if len(lines) > need {
				rawLogs = append(rawLogs, lines[:need]...)
				truncated = true
				break
			}
			rawLogs = append(rawLogs, lines...)
			seen += total
			continue
		}

		lines, err := s.cfg.RunStore.GetStepLogs(ctx, id, st.ID)
		if err != nil {
			logger.Error("web: failed to get step logs", "run_id", id, "step_id", st.ID, "error", err)
			return nil, false, err
		}
		if len(lines) == 0 {
			continue
		}
		for _, line := range lines {
			if seen < offset {
				seen++
				continue
			}
			if len(rawLogs) < maxLines {
				rawLogs = append(rawLogs, line)
				seen++
			} else {
				truncated = true
				break
			}
		}
		if truncated {
			break
		}
	}

	return rawLogs, truncated, nil
}
