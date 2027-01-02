package web

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type runBrief struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Workflow    string    `json:"workflow"`
	Repo        string    `json:"repo"`
	Status      string    `json:"status"`
	StartedAt   time.Time `json:"started_at"`
	DurationSec int64     `json:"duration_sec"`
}

type runDetail struct {
	runBrief
	EndedAt time.Time `json:"ended_at,omitzero"`
	Driver  string    `json:"driver"`
	Steps   []runStep `json:"steps"`
}

type runStep struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	ExitCode    int    `json:"exit_code"`
	DurationSec int64  `json:"duration_sec"`
	LogLines    int    `json:"log_lines"`
}

func briefRun(run *history.RunRecord) runBrief {
	brief := runBrief{
		ID: run.ID, Name: run.Name, Workflow: run.Workflow, Repo: run.Repo,
		Status: string(run.Status), StartedAt: run.StartedAt, DurationSec: run.DurationSec,
	}
	if runActive(run) && brief.DurationSec == 0 && !run.StartedAt.IsZero() {
		brief.DurationSec = int64(time.Since(run.StartedAt).Seconds())
	}
	return brief
}

// runAnswer is what a tool tells about one run.
func runAnswer(run *history.RunRecord) runDetail {
	detail := runDetail{runBrief: briefRun(run), EndedAt: run.EndedAt, Driver: run.Driver, Steps: []runStep{}}
	for _, step := range run.Steps {
		if step != nil {
			detail.Steps = append(detail.Steps, runStep{
				ID: step.ID, Name: step.Name, Status: string(step.Status),
				ExitCode: step.ExitCode, DurationSec: step.DurationSec, LogLines: step.LogLines,
			})
		}
	}
	return detail
}

type statusInput struct{}

type listRunsInput struct {
	Repo   string `json:"repo,omitempty" jsonschema:"only runs of this repository: owner/name as in the repo of a run, or its alias"`
	Status string `json:"status,omitempty" jsonschema:"one of queued, running, success, failed, cancelled, skipped, interrupted"`
	Search string `json:"search,omitempty" jsonschema:"text to search for"`
	Limit  int    `json:"limit,omitempty" jsonschema:"number of runs, 20 by default, at most 100"`
	Offset int    `json:"offset,omitempty" jsonschema:"number of runs to skip"`
}

type getRunInput struct {
	Run string `json:"run" jsonschema:"full run id, or latest"`
}

type getEventsInput struct {
	Runner string `json:"runner,omitempty" jsonschema:"only events of this runner"`
	Level  string `json:"level,omitempty" jsonschema:"info, warning or error"`
	Search string `json:"search,omitempty" jsonschema:"text to search for"`
	Limit  int    `json:"limit,omitempty" jsonschema:"number of events, 50 by default, at most 500"`
	Before int64  `json:"before,omitempty" jsonschema:"only events older than the event with this id"`
}

type statusAnswer struct {
	Name            string       `json:"name"`
	Version         string       `json:"version"`
	RunnerConnected bool         `json:"runner_connected"`
	Slots           slotsAnswer  `json:"slots"`
	Runners         []RunnerInfo `json:"runners"`
	CPU             cpuAnswer    `json:"cpu"`
	Memory          memoryAnswer `json:"memory"`
}

type slotsAnswer struct {
	Total int `json:"total"`
	Used  int `json:"used"`
	Free  int `json:"free"`
}

type cpuAnswer struct {
	Cores       int      `json:"cores"`
	UsedPercent *float64 `json:"used_percent"`
}

type memoryAnswer struct {
	UsedBytes  uint64 `json:"used_bytes"`
	TotalBytes uint64 `json:"total_bytes"`
}

type runsAnswer struct {
	Runs  []runBrief `json:"runs"`
	Total int        `json:"total"`
}

type eventsAnswer struct {
	Events  []history.RunnerEvent `json:"events"`
	HasMore bool                  `json:"has_more"`
}

var runStatuses = []string{"queued", "running", "success", "failed", "cancelled", "skipped", "interrupted"}

// toolLimit gives the default for 0 and less, and never more than maximum.
func toolLimit(asked, fallback, maximum int) string {
	if asked <= 0 {
		asked = fallback
	}
	return strconv.Itoa(min(asked, maximum))
}

func (s *Server) statusTool(ctx context.Context, _ *mcp.CallToolRequest, _ statusInput) (*mcp.CallToolResult, any, error) {
	var name nameResponse
	var status StatusResponse
	answer := statusAnswer{}
	if err := s.readAPI(ctx, "/api/name", nil, &name); err != nil {
		return nil, nil, err
	}
	if err := s.readAPI(ctx, "/api/status", nil, &status); err != nil {
		return nil, nil, err
	}
	if err := s.readAPI(ctx, "/api/runners", nil, &answer.Runners); err != nil {
		return nil, nil, err
	}
	answer.Name, answer.Version, answer.RunnerConnected = name.Name, status.Version, status.DaemonConnected
	answer.Slots = slotsAnswer{
		Total: status.MaxConcurrentJobs,
		Used:  status.ActiveJobs,
		Free:  max(status.MaxConcurrentJobs-status.ActiveJobs, 0),
	}
	answer.CPU = cpuAnswer{Cores: status.CPUCores, UsedPercent: status.HostCPU}
	answer.Memory = memoryAnswer{UsedBytes: status.HostMemUsed, TotalBytes: status.HostMemTotal}
	return nil, answer, nil
}

func (s *Server) listRunsTool(ctx context.Context, _ *mcp.CallToolRequest, in listRunsInput) (*mcp.CallToolResult, any, error) {
	if in.Status != "" && !slices.Contains(runStatuses, in.Status) {
		return nil, nil, fmt.Errorf("unknown status %q, use one of %s", in.Status, strings.Join(runStatuses, ", "))
	}
	var list RunsListResponse
	err := s.readAPI(ctx, "/api/runs", url.Values{
		"repo":   {in.Repo},
		"status": {in.Status},
		"q":      {in.Search},
		"limit":  {toolLimit(in.Limit, 20, 100)},
		"offset": {strconv.Itoa(in.Offset)},
	}, &list)
	if err != nil {
		return nil, nil, err
	}
	answer := runsAnswer{Runs: []runBrief{}, Total: list.Total}
	for _, run := range list.Runs {
		answer.Runs = append(answer.Runs, briefRun(run))
	}
	return nil, answer, nil
}

func (s *Server) getRunTool(ctx context.Context, _ *mcp.CallToolRequest, in getRunInput) (*mcp.CallToolResult, any, error) {
	id, err := s.resolveRun(ctx, in.Run)
	if err != nil {
		return nil, nil, err
	}
	run, err := s.readRun(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	return nil, runAnswer(run), nil
}

func (s *Server) getEventsTool(ctx context.Context, _ *mcp.CallToolRequest, in getEventsInput) (*mcp.CallToolResult, any, error) {
	query := url.Values{"limit": {toolLimit(in.Limit, 50, 500)}} // the API's own default is 150
	for key, value := range map[string]string{"runner": in.Runner, "level": in.Level, "q": in.Search} {
		if value != "" {
			query.Set(key, value)
		}
	}
	if in.Before != 0 {
		query.Set("before", strconv.FormatInt(in.Before, 10))
	}
	var page history.RunnerEventPage
	if err := s.readAPI(ctx, "/api/runner-events", query, &page); err != nil {
		return nil, nil, err
	}
	if page.Events == nil {
		page.Events = []history.RunnerEvent{}
	}
	slices.Reverse(page.Events) // the API gives a page oldest first
	return nil, eventsAnswer{Events: page.Events, HasMore: page.HasMore}, nil
}

// addLookTools registers status, runs, one run and runner events.
func (s *Server) addLookTools(srv *mcp.Server) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "actr_status",
		Description: "Server name and version, whether the runner is connected, job slots, runners, CPU and memory.",
		Annotations: readOnly,
	}, s.statusTool)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "actr_list_runs",
		Description: "Runs, newest first, and the total. actr knows a job only once it has taken it; a queued job is visible only at GitHub.",
		Annotations: readOnly,
	}, s.listRunsTool)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "actr_get_run",
		Description: "One run with its steps. A step that runs now still shows as queued until it ends.",
		Annotations: readOnly,
	}, s.getRunTool)
	mcp.AddTool(srv, &mcp.Tool{
		Name:        "actr_get_events",
		Description: "Runner activity, newest first.",
		Annotations: readOnly,
	}, s.getEventsTool)
}
