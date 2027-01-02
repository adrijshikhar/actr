package supervisor

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type longReload struct {
	s          *Supervisor
	old, next  *RepoWorker
	nextBroker *mockBrokerClient
	oldCloser  *trackingCloser
	deleted    atomic.Int32 // sessions deleted by the old worker
	completed  chan string  // conclusion of each reported completion
	release    func()       // lets the job end with success
	ended      atomic.Bool
	stop       context.CancelFunc
	startDone  chan error
}

// reloadPastDrainLimit replaces the worker while its job runs for longer than Reload waits.
func reloadPastDrainLimit(t *testing.T) *longReload {
	t.Helper()
	repo := config.RepoConfig{URL: "https://github.com/o/r1", MaxConcurrentJobs: 1}
	cfg := &config.SupervisorConfig{
		Version:   "1",
		ConfigDir: t.TempDir(),
		Global:    config.GlobalConfig{MaxConcurrentJobs: 2},
		Repos:     map[string]config.RepoConfig{"r1": repo},
	}
	s, err := NewSupervisor(cfg, "")
	require.NoError(t, err)
	s.reloadDrainTimeout = 30 * time.Millisecond

	r := &longReload{s: s, old: s.Workers()["r1"], oldCloser: &trackingCloser{}, completed: make(chan string, 4), startDone: make(chan error, 1)}
	started, release := make(chan struct{}), make(chan struct{})
	var released atomic.Bool
	r.release = func() {
		if released.CompareAndSwap(false, true) {
			close(release)
		}
	}
	broker := &mockBrokerClient{msgQueue: make(chan *protocol.BrokerMessage, 1), delFn: func(ctx context.Context) error {
		assert.NoError(t, ctx.Err())
		r.deleted.Add(1)
		return nil
	}}
	broker.msgQueue <- &protocol.BrokerMessage{MessageID: 1, MessageType: "RunnerJobRequest"}
	r.old.dockerCloser = r.oldCloser
	r.old.SetBrokerClient(broker)
	r.old.SetRunServiceClient(&mockRunServiceClient{completeFn: func(_ context.Context, _, _ string, req *protocol.CompleteJobRequest) error {
		r.completed <- req.Conclusion
		return nil
	}})
	r.old.SetCoordinator(&mockCoordinator{executeFn: func(ctx context.Context, job *protocol.JobSpecification, _, _ string) (*protocol.CompleteJobRequest, error) {
		close(started)
		defer r.ended.Store(true)
		conclusion := "success"
		select {
		case <-release:
		case <-ctx.Done():
			// A daemon shutdown also ends the context, but only a cancel from GitHub may cut this job short.
			if errors.Is(context.Cause(ctx), context.Canceled) {
				conclusion = "cancelled"
			} else {
				<-release
			}
		}
		return &protocol.CompleteJobRequest{JobID: job.JobID, PlanID: job.PlanID, Conclusion: conclusion}, nil
	}})

	ctx, cancel := context.WithCancel(context.Background())
	r.stop = cancel
	go func() { r.startDone <- s.start(ctx, 5*time.Second, time.Second) }()
	t.Cleanup(func() { r.release(); cancel() })
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("job did not start")
	}

	changed := *cfg
	repo.MaxConcurrentJobs = 2
	changed.Repos = map[string]config.RepoConfig{"r1": repo}
	require.NoError(t, s.Reload(&changed))

	r.next = s.Workers()["r1"]
	require.NotSame(t, r.old, r.next)
	r.nextBroker = &mockBrokerClient{msgQueue: make(chan *protocol.BrokerMessage, 1)}
	r.next.SetBrokerClient(r.nextBroker)
	return r
}

func TestSupervisor_ReloadCancelReachesReplacedWorkersJob(t *testing.T) {
	r := reloadPastDrainLimit(t)

	r.nextBroker.msgQueue <- &protocol.BrokerMessage{MessageID: 2, MessageType: "JobCancellation", Body: `{"jobId":"job-1"}`}

	select {
	case got := <-r.completed:
		assert.Equal(t, "cancelled", got)
	case <-time.After(time.Second):
		t.Fatal("the cancel did not reach the job")
	}
}

func TestSupervisor_ShutdownAfterReloadWaitsForReplacedWorkersJob(t *testing.T) {
	r := reloadPastDrainLimit(t)

	assert.EqualValues(t, 1, r.deleted.Load(), "old session deleted")
	require.Eventually(t, func() bool { n, _ := r.nextBroker.polls(); return n > 0 }, time.Second, 5*time.Millisecond, "replacement polls")
	assert.False(t, r.ended.Load(), "replacement started before the job ended")

	r.stop()
	select {
	case err := <-r.startDone:
		t.Fatal(err, "start returned while the replaced worker's job still ran")
	case <-time.After(150 * time.Millisecond):
	}
	assert.False(t, r.oldCloser.closed.Load(), "worker closed while its job ran")

	r.release()
	select {
	case err := <-r.startDone:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("start did not return")
	}
	require.Len(t, r.completed, 1)
	assert.Equal(t, "success", <-r.completed)
	assert.True(t, r.oldCloser.closed.Load())
	assert.EqualValues(t, 1, r.deleted.Load())
}
