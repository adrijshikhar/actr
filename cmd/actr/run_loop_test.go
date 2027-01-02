package main

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/power"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/adrijshikhar/actr/internal/supervisor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// loopFake is GitHub and the job executor: a Busy poll only gets what is in busyQueue,
// and a job runs until the test finishes it or its context ends.
type loopFake struct {
	queue, busyQueue chan *protocol.BrokerMessage
	started          chan string
	finish           chan struct{}
	cleanup          time.Duration // how long a stopped job still needs
	completeErr      error

	mu       sync.Mutex
	statuses []protocol.RunnerStatus
	events   []string
}

func newLoopFake() *loopFake {
	return &loopFake{
		queue:     make(chan *protocol.BrokerMessage, 8),
		busyQueue: make(chan *protocol.BrokerMessage, 8),
		started:   make(chan string, 8),
		finish:    make(chan struct{}),
	}
}

func (f *loopFake) record(event string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, event)
}

func (f *loopFake) log() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.events)
}

func (f *loopFake) polls() (int, protocol.RunnerStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.statuses) == 0 {
		return 0, ""
	}
	return len(f.statuses), f.statuses[len(f.statuses)-1]
}

func (f *loopFake) CreateSession(context.Context, string, int64, int64) error { return nil }
func (f *loopFake) AcknowledgeMessage(context.Context, string) error          { return nil }
func (f *loopFake) DeleteSession(context.Context) error {
	f.record("session deleted")
	return nil
}

func (f *loopFake) GetMessage(ctx context.Context, status protocol.RunnerStatus, _, _, _ string) (*protocol.BrokerMessage, error) {
	f.mu.Lock()
	f.statuses = append(f.statuses, status)
	f.mu.Unlock()
	queue := f.queue
	if status == protocol.StatusBusy {
		queue = f.busyQueue
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case msg := <-queue:
		return msg, nil
	}
}

func (f *loopFake) AcquireJob(_ context.Context, _, ref, _, _ string) (*protocol.JobSpecification, error) {
	return &protocol.JobSpecification{PlanID: "plan", JobID: ref}, nil
}

func (f *loopFake) CompleteJob(_ context.Context, _, _ string, req *protocol.CompleteJobRequest) error {
	f.record("complete " + req.JobID + " " + req.Conclusion)
	return f.completeErr
}

func (f *loopFake) ExecuteJob(ctx context.Context, job *protocol.JobSpecification, _, _ string) (*protocol.CompleteJobRequest, error) {
	f.started <- job.JobID
	select {
	case <-f.finish:
		return &protocol.CompleteJobRequest{JobID: job.JobID, Conclusion: "success"}, nil
	case <-ctx.Done():
		time.Sleep(f.cleanup)
		return nil, ctx.Err()
	}
}

func (f *loopFake) waitStarted(t *testing.T, id string) {
	t.Helper()
	select {
	case got := <-f.started:
		require.Equal(t, id, got)
	case <-time.After(5 * time.Second):
		t.Fatalf("job %s did not start", id)
	}
}

func (f *loopFake) waitStatus(t *testing.T, want protocol.RunnerStatus) {
	t.Helper()
	require.Eventually(t, func() bool { _, s := f.polls(); return s == want }, 5*time.Second, time.Millisecond, "poll with %s", want)
}

func loopJob(ref string) *protocol.BrokerMessage {
	return &protocol.BrokerMessage{MessageID: 1, MessageType: "RunnerJobRequest", Body: `{"runner_request_id":"` + ref + `"}`}
}

// startRunCommand runs `actr run` against the fake and returns its exit code.
func startRunCommand(t *testing.T, f *loopFake, args ...string) (stop context.CancelFunc, exit <-chan int) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	configDir, _ := createTestConfigDir(t, "http://127.0.0.1:1")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	ctx = WithBrokerClient(ctx, f)
	ctx = WithRunServiceClient(ctx, f)
	ctx = WithCoordinator(ctx, f)
	done := make(chan int, 1)
	go func() {
		var stdout, stderr bytes.Buffer
		done <- dispatchWithContext(ctx, append([]string{"run", "--config-dir", configDir}, args...), &stdout, &stderr)
	}()
	return cancel, done
}

func waitExit(t *testing.T, exit <-chan int) int {
	t.Helper()
	select {
	case code := <-exit:
		return code
	case <-time.After(10 * time.Second):
		t.Fatal("command did not return")
		return -1
	}
}

func cancelLoopJob(id string) *protocol.BrokerMessage {
	return &protocol.BrokerMessage{MessageID: 9, MessageType: "JobCancellation", Body: fmt.Sprintf(`{"jobId":%q}`, id)}
}

func TestRun_PollsBusyDuringJob(t *testing.T) {
	f := newLoopFake()
	stop, exit := startRunCommand(t, f)
	f.queue <- loopJob("job-1")
	f.waitStarted(t, "job-1")
	f.waitStatus(t, protocol.StatusBusy)
	f.finish <- struct{}{}
	f.waitStatus(t, protocol.StatusOnline)
	stop()
	assert.Equal(t, 0, waitExit(t, exit))
}

func TestRun_CancelStopsJob(t *testing.T) {
	f := newLoopFake()
	stop, exit := startRunCommand(t, f)
	f.queue <- loopJob("job-1")
	f.waitStarted(t, "job-1")
	f.waitStatus(t, protocol.StatusBusy)
	f.busyQueue <- cancelLoopJob("job-1")
	f.waitStatus(t, protocol.StatusOnline)
	assert.Equal(t, []string{"complete job-1 cancelled"}, f.log())
	stop()
	assert.Equal(t, 0, waitExit(t, exit))
}

func TestRun_ShutdownWaitsForRunningJob(t *testing.T) {
	f := newLoopFake()
	f.cleanup = 300 * time.Millisecond
	stop, exit := startRunCommand(t, f)
	f.queue <- loopJob("job-1")
	f.waitStarted(t, "job-1")
	f.waitStatus(t, protocol.StatusBusy)
	stop()
	assert.Equal(t, 0, waitExit(t, exit))
	// The fake returns no result at shutdown, which is reported as "failure", as before.
	assert.Equal(t, []string{"complete job-1 failure", "session deleted"}, f.log())
}

func TestRun_OnceExitsAfterTheJob(t *testing.T) {
	f := newLoopFake()
	f.completeErr = fmt.Errorf("report refused")
	_, exit := startRunCommand(t, f, "--once")
	f.queue <- loopJob("job-1")
	f.waitStarted(t, "job-1")
	f.waitStatus(t, protocol.StatusBusy)
	f.busyQueue <- loopJob("job-2")
	f.queue <- loopJob("job-3")
	require.Eventually(t, func() bool { return len(f.busyQueue) == 0 }, 5*time.Second, time.Millisecond)
	f.finish <- struct{}{}
	assert.NotEqual(t, 0, waitExit(t, exit), "the job's error is returned")
	assert.Empty(t, f.started)
	assert.Equal(t, []string{"complete job-1 success", "session deleted"}, f.log())
}

func TestRun_FailedReportDoesNotStopTheRunner(t *testing.T) {
	f := newLoopFake()
	f.completeErr = fmt.Errorf("report refused")
	stop, exit := startRunCommand(t, f)
	for _, id := range []string{"job-1", "job-2"} {
		f.queue <- loopJob(id)
		f.waitStarted(t, id)
		f.finish <- struct{}{}
	}
	stop()
	assert.Equal(t, 0, waitExit(t, exit))
}

// startLoop runs the job loop with a gate that the test can hold.
func startLoop(t *testing.T, f *loopFake, gate *supervisor.Gate) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	powerMgr := power.NewManager()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runJobLoop(ctx, runLoopDeps{
			cfg: &config.RunnerConfig{AgentName: "test"}, cfgDir: t.TempDir(),
			broker: f, runService: f, coord: f, powerMgr: powerMgr, gate: gate,
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			assert.NoError(t, err)
		case <-time.After(10 * time.Second):
			t.Error("loop did not return")
		}
		_ = powerMgr.Close()
	})
}

func counts(gate *supervisor.Gate) []int {
	active, polling := gate.Hold(time.Minute)
	return []int{active, polling}
}

// Hold rule 3: a hold does not end an open poll.
func TestRun_HoldKeepsOpenPoll(t *testing.T) {
	f := newLoopFake()
	var gate supervisor.Gate
	startLoop(t, f, &gate)
	f.waitStatus(t, protocol.StatusOnline)
	gate.Hold(time.Minute)
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, []int{0, 1}, counts(&gate))
	n, _ := f.polls()
	assert.Equal(t, 1, n)
}

// Hold rules 2 and 4: a running job keeps a Busy poll open under a hold, and its end ends it.
func TestRun_HoldPollsBusyOnlyDuringJob(t *testing.T) {
	f := newLoopFake()
	var gate supervisor.Gate
	startLoop(t, f, &gate)
	f.waitStatus(t, protocol.StatusOnline)
	gate.Hold(time.Minute)
	f.queue <- loopJob("job-1") // arrives on the poll that was already open
	f.waitStarted(t, "job-1")
	f.waitStatus(t, protocol.StatusBusy)
	require.Eventually(t, func() bool { return slices.Equal([]int{1, 1}, counts(&gate)) }, 5*time.Second, time.Millisecond)
	before, _ := f.polls()

	f.finish <- struct{}{}
	require.Eventually(t, func() bool { return slices.Equal([]int{0, 0}, counts(&gate)) }, 5*time.Second, time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	n, _ := f.polls()
	assert.Equal(t, before, n, "no new poll")

	gate.Release()
	f.waitStatus(t, protocol.StatusOnline)
}
