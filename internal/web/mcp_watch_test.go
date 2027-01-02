package web

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// watchStore serves one run whose status the test may change while a watch waits.
type watchStore struct {
	mockRunStore
	mu    sync.Mutex
	run   history.RunRecord
	reads chan struct{} // one signal per read, so a test knows the watch is waiting
}

func (w *watchStore) GetRun(_ context.Context, _ string) (*history.RunRecord, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.reads != nil {
		select {
		case w.reads <- struct{}{}:
		default:
		}
	}
	run := w.run
	return &run, nil
}

func (w *watchStore) setStatus(status monitor.StepStatus) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.run.Status = status
}

// watchServer serves the run store with the watch interval of a test.
func watchServer(t *testing.T, status monitor.StepStatus) (*Server, *watchStore) {
	t.Helper()
	store := &watchStore{run: history.RunRecord{ID: "run-1", Status: status}, reads: make(chan struct{}, 64)}
	srv := authServer(t, ServerConfig{Host: "127.0.0.1"})
	srv.cfg.RunStore = store
	srv.watchEvery = 5 * time.Millisecond
	return srv, store
}

func watchInput(timeout int) watchRunInput {
	return watchRunInput{Run: "run-1", TimeoutSeconds: timeout}
}

func TestWatchTool_OverRunAnswersAtOnce(t *testing.T) {
	srv, _ := watchServer(t, monitor.StatusFailed)

	answer, err := srv.watchRun(t.Context(), watchInput(50))
	require.NoError(t, err)
	assert.True(t, answer.Finished)
	assert.Equal(t, "run-1", answer.Run.ID)
	assert.Equal(t, "failed", answer.Run.Status)
}

func TestWatchTool_RunThatEndsWhileWaiting(t *testing.T) {
	srv, store := watchServer(t, monitor.StatusRunning)

	done := make(chan watchAnswer, 1)
	go func() {
		answer, err := srv.watchRun(t.Context(), watchInput(50))
		assert.NoError(t, err)
		done <- answer
	}()
	<-store.reads
	store.setStatus(monitor.StatusSuccess)

	answer := <-done
	assert.True(t, answer.Finished)
	assert.Equal(t, "success", answer.Run.Status)
}

func TestWatchTool_TimeIsOverWhileRunning(t *testing.T) {
	srv, _ := watchServer(t, monitor.StatusQueued)

	answer, err := srv.watchRun(t.Context(), watchInput(1))
	require.NoError(t, err)
	assert.False(t, answer.Finished)
	assert.Equal(t, "queued", answer.Run.Status)
}

func TestWatchTool_TimeoutLimits(t *testing.T) {
	tests := map[int]time.Duration{
		0:    30 * time.Second,
		-5:   30 * time.Second,
		1:    time.Second,
		50:   50 * time.Second,
		51:   50 * time.Second,
		1000: 50 * time.Second,
	}
	for seconds, want := range tests {
		assert.Equal(t, want, watchTimeout(seconds), "timeout_seconds %d", seconds)
	}
}

func TestWatchTool_ClientLeavesEndsTheWait(t *testing.T) {
	srv, store := watchServer(t, monitor.StatusRunning)
	ctx, cancel := context.WithCancel(t.Context())

	done := make(chan error, 1)
	go func() {
		_, err := srv.watchRun(ctx, watchInput(50))
		done <- err
	}()
	<-store.reads
	cancel()

	select {
	case err := <-done:
		assert.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("the wait went on after the client left")
	}
}

func TestWatchTool_ServerStopEndsTheWait(t *testing.T) {
	srv, store := watchServer(t, monitor.StatusRunning)

	done := make(chan error, 1)
	go func() {
		_, err := srv.watchRun(t.Context(), watchInput(50))
		done <- err
	}()
	<-store.reads
	require.NoError(t, srv.Stop())

	select {
	case err := <-done:
		assert.Error(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the wait went on after the server stopped")
	}
}

func TestWatchTool_OverMCPClient(t *testing.T) {
	srv, _ := watchServer(t, monitor.StatusFailed)
	session := mcpClient(t, srv)

	var answer watchAnswer
	require.Empty(t, callTool(t, session, "actr_watch_run", map[string]any{"run": "run-1", "timeout_seconds": 1}, &answer))
	assert.True(t, answer.Finished)
	assert.Equal(t, "run-1", answer.Run.ID)
}

func TestWatchTool_ClientLeavesOverHTTP(t *testing.T) {
	srv, store := watchServer(t, monitor.StatusRunning)
	session := mcpClient(t, srv)
	ctx, cancel := context.WithCancel(t.Context())
	left := make(chan struct{})
	go func() {
		defer close(left)
		_, _ = session.CallTool(ctx, &mcp.CallToolParams{Name: "actr_watch_run", Arguments: map[string]any{"run": "run-1", "timeout_seconds": 50}})
	}()
	<-store.reads
	cancel()
	<-left
	// The wait looks every 5 ms, so a look within half a second means that it goes on.
	require.Eventually(t, func() bool {
		for len(store.reads) > 0 {
			<-store.reads
		}
		select {
		case <-store.reads:
			return false
		case <-time.After(500 * time.Millisecond):
			return true
		}
	}, 10*time.Second, time.Millisecond, "the wait went on after the client left")
}
