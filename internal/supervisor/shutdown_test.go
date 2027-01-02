package supervisor

import (
	"context"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSupervisor_DaemonShutdownInterruptsJobsAfterDrain(t *testing.T) {
	s, err := NewSupervisor(&config.SupervisorConfig{
		Version: "1",
		Global:  config.GlobalConfig{MaxConcurrentJobs: 1},
		Repos:   map[string]config.RepoConfig{"r1": {URL: "https://github.com/o/r1"}},
	}, "")
	require.NoError(t, err)
	w := s.Workers()["r1"]
	w.SetBrokerClient(&drainCheckBroker{})
	started := make(chan struct{})
	cause := make(chan error, 1)
	completed := make(chan string, 1)
	w.SetRunServiceClient(&mockRunServiceClient{
		acquireFn: (&drainCheckRunClient{}).AcquireJob,
		completeFn: func(_ context.Context, _, _ string, req *protocol.CompleteJobRequest) error {
			completed <- req.Conclusion
			return nil
		},
	})
	w.SetCoordinator(&mockCoordinator{executeFn: func(ctx context.Context, job *protocol.JobSpecification, _, _ string) (*protocol.CompleteJobRequest, error) {
		close(started)
		<-ctx.Done()
		cause <- context.Cause(ctx)
		return &protocol.CompleteJobRequest{JobID: job.JobID, Conclusion: "cancelled"}, nil
	}})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- s.start(ctx, 30*time.Millisecond, time.Second) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("job did not start")
	}
	require.NoError(t, s.Stop())
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("supervisor missed its shutdown deadline")
	}
	assert.ErrorIs(t, <-cause, engine.ErrDaemonShutdown)
	assert.Equal(t, "cancelled", <-completed)
}
