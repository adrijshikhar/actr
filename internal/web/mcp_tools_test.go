package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func toolRuns(n int) []*history.RunRecord {
	runs, now := make([]*history.RunRecord, n), time.Now()
	for i := range runs {
		runs[i] = &history.RunRecord{
			ID: fmt.Sprintf("run-%03d", i), Name: "build", Workflow: "ci", Repo: "o/r",
			Status: "success", Owner: "o", Driver: "host",
			StartedAt: now.Add(-time.Duration(i+1) * time.Minute), EndedAt: now.Add(-time.Duration(i) * time.Minute), DurationSec: 60, // newest first
		}
	}
	return runs
}

// toolsClient is a client of a server that cannot reach the real service.
func toolsClient(t *testing.T, cfg ServerConfig) *mcp.ClientSession {
	t.Helper()
	if cfg.ConfigDir == "" {
		cfg.ConfigDir = t.TempDir()
	}
	if cfg.DaemonController == nil {
		cfg.DaemonController = &mockDaemonController{statusStr: "running"}
	}
	return mcpClient(t, NewServer(cfg))
}

func TestTools_AreTheSix(t *testing.T) {
	names := func(session *mcp.ClientSession) []string {
		res, err := session.ListTools(t.Context(), nil)
		require.NoError(t, err)
		var got []string
		for _, tool := range res.Tools {
			require.NotNil(t, tool.Annotations, tool.Name)
			assert.True(t, tool.Annotations.ReadOnlyHint, tool.Name)
			got = append(got, tool.Name)
		}
		return got
	}
	want := []string{"actr_status", "actr_list_runs", "actr_get_run", "actr_get_logs", "actr_get_events", "actr_watch_run"}
	assert.ElementsMatch(t, want, names(toolsClient(t, ServerConfig{})))

	srv := authServer(t, ServerConfig{Host: "127.0.0.1"})
	key := newKey(t, srv, "boss", webauth.Admin)
	rec := serve(t, srv, mcpCall("/mcp", mcpListTools, key))
	for _, name := range want {
		assert.Contains(t, rec.Body.String(), `"`+name+`"`)
	}
	assert.Equal(t, len(want), strings.Count(rec.Body.String(), `"readOnlyHint":true`))
}

func TestStatusTool(t *testing.T) {
	type answer struct {
		Name            string `json:"name"`
		Version         string `json:"version"`
		RunnerConnected bool   `json:"runner_connected"`
		Slots           struct {
			Total, Used, Free int
		} `json:"slots"`
		Runners []RunnerInfo `json:"runners"`
		CPU     struct {
			Cores int `json:"cores"`
		} `json:"cpu"`
		Memory map[string]uint64 `json:"memory"`
	}
	runs := toolRuns(3)
	for _, run := range runs {
		run.Status = "running"
	}
	runners := &mockRunnerProvider{runners: []RunnerInfo{{Name: "r1", Repo: "o/r", Status: "busy"}}}

	var got answer
	require.Empty(t, callTool(t, toolsClient(t, ServerConfig{
		Name: "home-server", Version: "1.2.3", MaxConcurrentJobs: 4,
		RunStore: &mockRunStore{runs: runs}, RunnerProvider: runners,
	}), "actr_status", nil, &got))
	assert.Equal(t, "home-server", got.Name)
	assert.Equal(t, "1.2.3", got.Version)
	assert.True(t, got.RunnerConnected)
	assert.Equal(t, 4, got.Slots.Total)
	assert.Equal(t, 3, got.Slots.Used)
	assert.Equal(t, 1, got.Slots.Free)
	require.Len(t, got.Runners, 1)
	assert.Equal(t, "r1", got.Runners[0].Name)
	assert.Positive(t, got.CPU.Cores)
	assert.Contains(t, got.Memory, "total_bytes")

	got = answer{}
	require.Empty(t, callTool(t, toolsClient(t, ServerConfig{
		MaxConcurrentJobs: 1, RunStore: &mockRunStore{runs: runs},
		DaemonController: &mockDaemonController{statusStr: "stopped"},
	}), "actr_status", nil, &got))
	assert.False(t, got.RunnerConnected)
	assert.Zero(t, got.Slots.Free, "never below 0")
}

func TestListRunsTool(t *testing.T) {
	type answer struct {
		Runs  []map[string]any `json:"runs"`
		Total int              `json:"total"`
	}
	runs := toolRuns(120)
	runs[7].Status, runs[7].Repo, runs[7].Name = "failed", "o/other", "needle"
	runs[8].Status, runs[8].DurationSec, runs[8].EndedAt = "running", 0, time.Time{}
	session := toolsClient(t, ServerConfig{RunStore: &mockRunStore{runs: runs}})
	list := func(args map[string]any) answer {
		var got answer
		require.Empty(t, callTool(t, session, "actr_list_runs", args, &got))
		return got
	}

	got := list(nil)
	assert.Len(t, got.Runs, 20)
	assert.Equal(t, 120, got.Total)
	keys := make([]string, 0, len(got.Runs[0]))
	for key := range got.Runs[0] {
		keys = append(keys, key)
	}
	assert.ElementsMatch(t, []string{"id", "name", "workflow", "repo", "status", "started_at", "duration_sec"}, keys)
	assert.Len(t, list(map[string]any{"limit": 1000}).Runs, 100)
	assert.Len(t, list(map[string]any{"limit": -1}).Runs, 20)
	assert.Equal(t, "run-002", list(map[string]any{"offset": 2}).Runs[0]["id"])

	for _, filter := range []map[string]any{{"repo": "o/other"}, {"status": "failed"}, {"search": "needle"}} {
		got = list(filter)
		require.Len(t, got.Runs, 1, filter)
		assert.Equal(t, "run-007", got.Runs[0]["id"])
	}
	active := list(map[string]any{"status": "running"}).Runs[0]
	started, err := time.Parse(time.RFC3339, active["started_at"].(string))
	require.NoError(t, err)
	assert.Positive(t, active["duration_sec"])
	assert.LessOrEqual(t, active["duration_sec"], time.Since(started).Seconds())

	var none answer
	msg := callTool(t, session, "actr_list_runs", map[string]any{"status": "failure"}, &none)
	for _, word := range []string{"running", "success", "failed", "cancelled", "skipped", "interrupted"} {
		assert.Contains(t, msg, word)
	}

	var empty map[string]any
	require.Empty(t, callTool(t, toolsClient(t, ServerConfig{RunStore: &mockRunStore{}}), "actr_list_runs", nil, &empty))
	assert.Equal(t, map[string]any{"runs": []any{}, "total": float64(0)}, empty)
}

func TestGetRunTool(t *testing.T) {
	runs := toolRuns(2)
	store := &mockRunStore{runs: runs, steps: map[string][]*history.StepRecord{
		"run-000": {{ID: "1", Name: "test", Status: "failed", ExitCode: 2, DurationSec: 5, LogLines: 9}},
	}}
	session := toolsClient(t, ServerConfig{RunStore: store})

	for _, id := range []string{"run-000", "latest"} {
		var got runDetail
		require.Empty(t, callTool(t, session, "actr_get_run", map[string]any{"run": id}, &got))
		assert.Equal(t, "run-000", got.ID)
		assert.Equal(t, "host", got.Driver)
		assert.False(t, got.EndedAt.IsZero())
		assert.Equal(t, []runStep{{ID: "1", Name: "test", Status: "failed", ExitCode: 2, DurationSec: 5, LogLines: 9}}, got.Steps)
	}

	var got runDetail
	assert.Equal(t, "run not found", callTool(t, session, "actr_get_run", map[string]any{"run": "nope"}, &got))
	empty := toolsClient(t, ServerConfig{RunStore: &mockRunStore{}})
	assert.Equal(t, "no runs yet", callTool(t, empty, "actr_get_run", map[string]any{"run": "latest"}, &got))
}

func TestEventsTool(t *testing.T) {
	store := runnerEventTestStore(t)
	for i := range 60 {
		_, err := store.RecordRunnerEvent(context.Background(), history.RunnerEvent{
			Runner: "r1", Level: "info", Message: fmt.Sprintf("event %d", i),
		})
		require.NoError(t, err)
	}
	insertRunnerEvent(t, store, "r2", "error", "broken")
	session := toolsClient(t, ServerConfig{RunnerEvents: store})
	events := func(args map[string]any) history.RunnerEventPage {
		var got history.RunnerEventPage
		require.Empty(t, callTool(t, session, "actr_get_events", args, &got))
		return got
	}

	got := events(nil)
	require.Len(t, got.Events, 50)
	assert.True(t, got.HasMore)
	assert.Equal(t, "broken", got.Events[0].Message)
	assert.Len(t, events(map[string]any{"limit": 1000}).Events, 61)
	older := events(map[string]any{"before": got.Events[49].ID})
	assert.Len(t, older.Events, 11)
	assert.Less(t, older.Events[0].ID, got.Events[49].ID)
	for _, filter := range []map[string]any{{"runner": "r2"}, {"level": "error"}, {"search": "broke"}} {
		assert.Len(t, events(filter).Events, 1, filter)
	}

	var none history.RunnerEventPage
	assert.Equal(t, "invalid level", callTool(t, session, "actr_get_events", map[string]any{"level": "loud"}, &none))
}
