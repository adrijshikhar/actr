package supervisor

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/adrijshikhar/actr/internal/runnerlog"
	"github.com/stretchr/testify/require"
)

type blockedRunnerEventWriter struct {
	entered chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *blockedRunnerEventWriter) RecordRunnerEvent(ctx context.Context, _ history.RunnerEvent) (bool, error) {
	s.once.Do(func() { close(s.entered) })
	select {
	case <-s.release:
		return false, errors.New("event write failed")
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

func (*blockedRunnerEventWriter) PruneRunnerEvents(context.Context, time.Time) error { return nil }

type offlineBroker struct {
	mockBrokerClient
}

func (*offlineBroker) GetMessage(context.Context, protocol.RunnerStatus, string, string, string) (*protocol.BrokerMessage, error) {
	return nil, errors.New("no active session")
}

func TestRepoWorkerOfflineRetriesCollapseIntoOneRunnerEvent(t *testing.T) {
	store, err := history.NewSQLiteStore(filepath.Join(t.TempDir(), "history.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()
	recorder := runnerlog.New(store)
	defer recorder.Close()

	const attempts = 20
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute)
		defer cancel()
		calls := 0
		broker := &offlineBroker{mockBrokerClient: mockBrokerClient{
			createFn: func(context.Context, string, int64, int64) error {
				calls++
				if calls > attempts {
					cancel()
				}
				return syscall.ECONNREFUSED
			},
		}}
		resMgr, err := NewResourceManager(1)
		require.NoError(t, err)
		worker := &RepoWorker{
			repoAlias:    "demo",
			agentName:    "demo",
			brokerClient: broker,
			resMgr:       resMgr,
			repoSem:      make(chan struct{}, 1),
			runnerEvents: recorder,
		}
		worker.runLoop(ctx, ctx)
		require.Equal(t, attempts+1, calls)
	})
	recorder.Close()

	page, err := store.ListRunnerEvents(t.Context(), history.RunnerEventQuery{Limit: 150})
	require.NoError(t, err)
	require.Len(t, page.Events, 1)
	require.Equal(t, "Cannot reach GitHub: connection refused", page.Events[0].Message)
	require.Equal(t, attempts, page.Events[0].Count)
	require.True(t, page.Events[0].LastAt.After(page.Events[0].At))
}

func TestRepoWorkerJobCompletesWhileRunnerEventWriteIsBlocked(t *testing.T) {
	writer := &blockedRunnerEventWriter{entered: make(chan struct{}), release: make(chan struct{})}
	recorder := runnerlog.New(writer)
	defer recorder.Close()
	defer close(writer.release)

	worker := &RepoWorker{
		repoAlias:        "demo",
		runnerEvents:     recorder,
		resMgr:           &ResourceManager{},
		runServiceClient: &mockRunServiceClient{},
		coordinator: &mockCoordinator{
			executeFn: func(ctx context.Context, _ *protocol.JobSpecification, _, _ string) (*protocol.CompleteJobRequest, error) {
				select {
				case <-writer.entered:
					return &protocol.CompleteJobRequest{Conclusion: "success"}, nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			},
		},
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- worker.dispatchJob(ctx, protocol.JobRequestReference{}) }()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-ctx.Done():
		t.Fatal("job waited for its runner event write")
	}
}
