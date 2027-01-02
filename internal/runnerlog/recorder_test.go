package runnerlog

import (
	"context"
	"fmt"
	"net/url"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecorderMasksJobSecretsAndUsesSafeErrorReasons(t *testing.T) {
	store, err := history.NewSQLiteStore(filepath.Join(t.TempDir(), "history.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()
	recorder := New(store)
	job := &protocol.JobSpecification{
		JobID:    "job-123",
		JobName:  "Release secret-value job-token runtime-token broker-token endpoint-token https://jobs.example.test",
		JobToken: "job-token",
		ContextData: map[string]any{
			"secrets": map[string]any{"DEPLOY": "secret-value"},
		},
		Environment: map[string]string{"ACTIONS_RUNTIME_TOKEN": "runtime-token"},
		Endpoints: []protocol.ServiceEndpoint{{
			URL:           "https://jobs.example.test",
			Authorization: &protocol.EndpointAuthorization{Parameters: map[string]string{"AccessToken": "endpoint-token"}},
		}},
	}
	finish := recorder.Job("release", job, "broker-token")
	finish(&protocol.CompleteJobRequest{Conclusion: "cancelled"})
	recorder.ConnectionError("release", &protocol.HTTPStatusError{
		StatusCode: 503,
		Body:       "https://user:address-secret@example.test/?sessionId=session-id",
	})
	recorder.JobError("release", &url.Error{
		Op: "Post", URL: "https://example.test/?token=other-secret",
		Err: fmt.Errorf("call failed: %w", syscall.ECONNRESET),
	})
	recorder.Close()

	page, err := store.ListRunnerEvents(context.Background(), history.RunnerEventQuery{Limit: 150})
	require.NoError(t, err)
	require.Len(t, page.Events, 4)
	assert.Equal(t, "Job started: Release *** *** *** *** *** ***", page.Events[0].Message)
	assert.Contains(t, page.Events[1].Message, "Job finished: Release *** *** *** *** *** ***, cancelled after")
	assert.Equal(t, "Cannot reach GitHub: HTTP 503", page.Events[2].Message)
	assert.Equal(t, "Could not take the job: connection reset", page.Events[3].Message)
	assert.Equal(t, "job-123", page.Events[0].RunID)
}

func TestRecorderSuppressesConnectedAfterRepeatedSessionProblem(t *testing.T) {
	store, err := history.NewSQLiteStore(filepath.Join(t.TempDir(), "history.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()
	recorder := New(store)
	recorder.Connected("release")
	recorder.SessionClosed("release")
	recorder.Connected("release")
	recorder.SessionClosed("release")
	recorder.Connected("release")
	recorder.Connected("independent")
	recorder.Close()

	page, err := store.ListRunnerEvents(context.Background(), history.RunnerEventQuery{Limit: 150})
	require.NoError(t, err)
	require.Len(t, page.Events, 4)
	assert.Equal(t, "Connected to GitHub", page.Events[0].Message)
	assert.Equal(t, 2, page.Events[1].Count)
	assert.Equal(t, "Connected to GitHub", page.Events[2].Message)
	assert.Equal(t, "independent", page.Events[3].Runner)
}

func TestRecorderRecordsInterruptedJobFromDaemonShutdown(t *testing.T) {
	store, err := history.NewSQLiteStore(filepath.Join(t.TempDir(), "history.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })
	recorder := New(store)
	finish := recorder.Job("repo", &protocol.JobSpecification{JobID: "job-1", JobName: "CI"}, "")
	finish(&protocol.CompleteJobRequest{Conclusion: "cancelled", Interrupted: true})
	recorder.Close()

	page, err := store.ListRunnerEvents(context.Background(), history.RunnerEventQuery{Limit: 10})
	require.NoError(t, err)
	require.Len(t, page.Events, 2)
	assert.Contains(t, page.Events[1].Message, "Job finished: CI, interrupted after")
}
