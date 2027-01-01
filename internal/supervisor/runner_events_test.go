package supervisor

import (
	"context"
	"errors"
	"sync"
	"testing"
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

func TestRepoWorkerJobCompletesWhileRunnerEventWriteIsBlocked(t *testing.T) {
	writer := &blockedRunnerEventWriter{entered: make(chan struct{}), release: make(chan struct{})}
	recorder := runnerlog.New(writer)
	defer recorder.Close()
	defer close(writer.release)

	worker := &RepoWorker{
		repoAlias:        "demo",
		runnerEvents:     recorder,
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
