package supervisor

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockBrokerClient struct {
	msgQueue chan *protocol.BrokerMessage
	ackFn    func(ctx context.Context, id string) error
	delFn    func(ctx context.Context) error
	createFn func(ctx context.Context, agentName string, agentID int64, poolID int64) error
	token    string

	busyQueue chan *protocol.BrokerMessage // what GitHub sends to a Busy runner

	mu       sync.Mutex
	statuses []protocol.RunnerStatus // one per poll
}

// polls returns how many polls started and the status of the last one.
func (m *mockBrokerClient) polls() (int, protocol.RunnerStatus) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.statuses) == 0 {
		return 0, ""
	}
	return len(m.statuses), m.statuses[len(m.statuses)-1]
}

func (m *mockBrokerClient) CreateSession(ctx context.Context, agentName string, agentID int64, poolID int64) error {
	if m.createFn != nil {
		return m.createFn(ctx, agentName, agentID, poolID)
	}
	return nil
}

func (m *mockBrokerClient) Token() string {
	return m.token
}

func (m *mockBrokerClient) GetMessage(ctx context.Context, status protocol.RunnerStatus, v, os, arch string) (*protocol.BrokerMessage, error) {
	m.mu.Lock()
	m.statuses = append(m.statuses, status)
	m.mu.Unlock()
	queue := m.msgQueue
	if status == protocol.StatusBusy {
		queue = m.busyQueue
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case msg, ok := <-queue:
		if !ok {
			return nil, context.Canceled
		}
		return msg, nil
	}
}

func (m *mockBrokerClient) AcknowledgeMessage(ctx context.Context, id string) error {
	if m.ackFn != nil {
		return m.ackFn(ctx, id)
	}
	return nil
}

func (m *mockBrokerClient) DeleteSession(ctx context.Context) error {
	if m.delFn != nil {
		return m.delFn(ctx)
	}
	return nil
}

type mockRunServiceClient struct {
	acquireFn  func(ctx context.Context, runServiceURL, runnerRequestID, billingOwnerID, token string) (*protocol.JobSpecification, error)
	completeFn func(ctx context.Context, runServiceURL, token string, req *protocol.CompleteJobRequest) error
}

func (m *mockRunServiceClient) AcquireJob(ctx context.Context, runServiceURL, runnerRequestID, billingOwnerID, token string) (*protocol.JobSpecification, error) {
	if m.acquireFn != nil {
		return m.acquireFn(ctx, runServiceURL, runnerRequestID, billingOwnerID, token)
	}
	return &protocol.JobSpecification{PlanID: "plan-1", JobID: "job-1"}, nil
}

func (m *mockRunServiceClient) CompleteJob(ctx context.Context, runServiceURL, token string, req *protocol.CompleteJobRequest) error {
	if m.completeFn != nil {
		return m.completeFn(ctx, runServiceURL, token, req)
	}
	return nil
}

type mockCoordinator struct {
	executeFn func(ctx context.Context, job *protocol.JobSpecification, runServiceURL, token string) (*protocol.CompleteJobRequest, error)
}

func (m *mockCoordinator) ExecuteJob(ctx context.Context, job *protocol.JobSpecification, runServiceURL, token string) (*protocol.CompleteJobRequest, error) {
	if m.executeFn != nil {
		return m.executeFn(ctx, job, runServiceURL, token)
	}
	return &protocol.CompleteJobRequest{Conclusion: "success"}, nil
}

// TestRepoWorker_PermitReleasedOnPanic verifies that RAII executeWithGuards releases
// the global permit even if the job execution / coordinator panics.
func TestRepoWorker_PermitReleasedOnPanic(t *testing.T) {
	resMgr, err := NewResourceManager(1)
	if err != nil {
		t.Fatalf("failed to create resource manager: %v", err)
	}

	worker := &RepoWorker{
		repoAlias: "test-repo",
		resMgr:    resMgr,
		repoSem:   make(chan struct{}, 1),
	}

	ctx := context.Background()
	reqRef := protocol.JobRequestReference{RunnerRequestID: "123"}

	// 1. Verify panic is caught and permit is released
	err = worker.executeWithGuards(ctx, reqRef, func() error {
		if resMgr.ActiveCount() != 1 {
			t.Errorf("expected active count 1 inside guard, got %d", resMgr.ActiveCount())
		}
		panic("simulated fatal step panic")
	})

	if err == nil {
		t.Fatal("expected error from recovered panic, got nil")
	}
	if !strings.Contains(err.Error(), "simulated fatal step panic") {
		t.Fatalf("expected error message to contain panic string, got: %v", err)
	}

	if resMgr.ActiveCount() != 0 {
		t.Fatalf("expected resMgr.ActiveCount() == 0 after panic, got %d", resMgr.ActiveCount())
	}

	// 2. Verify normal execution also releases permit
	executed := false
	err = worker.executeWithGuards(ctx, reqRef, func() error {
		executed = true
		if resMgr.ActiveCount() != 1 {
			t.Errorf("expected active count 1 inside guard, got %d", resMgr.ActiveCount())
		}
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error during normal execution: %v", err)
	}
	if !executed {
		t.Fatal("expected function to have executed")
	}
	if resMgr.ActiveCount() != 0 {
		t.Fatalf("expected resMgr.ActiveCount() == 0 after normal execution, got %d", resMgr.ActiveCount())
	}
}

// TestRepoWorker_CapacityGating verifies that the worker does not poll the broker
// when global capacity is saturated, and resumes polling once a slot is freed.
func TestRepoWorker_CapacityGating(t *testing.T) {
	resMgr, err := NewResourceManager(1)
	if err != nil {
		t.Fatalf("failed to create resource manager: %v", err)
	}

	mockBroker := &mockBrokerClient{
		msgQueue: make(chan *protocol.BrokerMessage, 5),
	}

	worker := &RepoWorker{
		repoAlias:    "test-repo",
		resMgr:       resMgr,
		brokerClient: mockBroker,
		repoSem:      make(chan struct{}, 1),
	}

	// Saturate global capacity: active 1 of 1
	permit, err := resMgr.Acquire(context.Background())
	if err != nil {
		t.Fatalf("failed to acquire initial permit: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pollingCtx, cancelPolling := context.WithCancel(context.Background())
	defer cancelPolling()

	// Push a message to mock broker
	mockBroker.msgQueue <- &protocol.BrokerMessage{
		MessageType: "RunnerJobRequest",
		MessageID:   1,
		Body:        `{"runner_request_id":"req-1"}`,
	}

	go worker.runLoop(ctx, pollingCtx)

	// Since capacity is saturated (active == 1 == max), worker must wait on SlotAvailable
	time.Sleep(100 * time.Millisecond)

	if len(mockBroker.msgQueue) != 1 {
		t.Fatalf("expected message to remain in broker queue while saturated, remaining: %d", len(mockBroker.msgQueue))
	}

	// Release permit to free up capacity
	permit.Release()

	// Message should now be consumed by the worker
	deadline := time.Now().Add(1 * time.Second)
	consumed := false
	for time.Now().Before(deadline) {
		if len(mockBroker.msgQueue) == 0 {
			consumed = true
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	if !consumed {
		t.Fatalf("expected message to be consumed after permit release, remaining: %d", len(mockBroker.msgQueue))
	}
}

// TestRepoWorker_LocalConcurrencyCap verifies that a repository worker never exceeds
// repoCfg.MaxConcurrentJobs even when global capacity has excess headroom.
func TestRepoWorker_LocalConcurrencyCap(t *testing.T) {
	// Global capacity is 5, but repo cap is 1
	resMgr, err := NewResourceManager(5)
	if err != nil {
		t.Fatalf("failed to create resource manager: %v", err)
	}

	mockBroker := &mockBrokerClient{
		msgQueue: make(chan *protocol.BrokerMessage, 5),
	}

	jobExecuting := make(chan struct{})
	jobBlocker := make(chan struct{})

	mockCoord := &mockCoordinator{
		executeFn: func(ctx context.Context, job *protocol.JobSpecification, runServiceURL, token string) (*protocol.CompleteJobRequest, error) {
			jobExecuting <- struct{}{}
			<-jobBlocker
			return &protocol.CompleteJobRequest{Conclusion: "success"}, nil
		},
	}
	mockRunService := &mockRunServiceClient{
		acquireFn: func(ctx context.Context, runServiceURL, runnerRequestID, billingOwnerID, token string) (*protocol.JobSpecification, error) {
			return &protocol.JobSpecification{PlanID: "plan-1", JobID: "job-1"}, nil
		},
	}

	worker := &RepoWorker{
		repoAlias:        "test-repo",
		resMgr:           resMgr,
		brokerClient:     mockBroker,
		runServiceClient: mockRunService,
		coordinator:      mockCoord,
		repoSem:          make(chan struct{}, 1), // Max 1 concurrent job for this repo
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pollingCtx, cancelPolling := context.WithCancel(context.Background())
	defer cancelPolling()

	// Push 2 jobs into the broker queue
	mockBroker.msgQueue <- &protocol.BrokerMessage{
		MessageType: "RunnerJobRequest",
		MessageID:   1,
		Body:        `{"runner_request_id":"req-1"}`,
	}
	mockBroker.msgQueue <- &protocol.BrokerMessage{
		MessageType: "RunnerJobRequest",
		MessageID:   2,
		Body:        `{"runner_request_id":"req-2"}`,
	}

	go worker.runLoop(ctx, pollingCtx)

	// Wait for the first job to start executing
	select {
	case <-jobExecuting:
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for first job to start executing")
	}

	// Verify local repo semaphore is full (1/1)
	if len(worker.repoSem) != 1 {
		t.Fatalf("expected repoSem to be full (1), got %d", len(worker.repoSem))
	}

	// Verify the second message is NOT dequeued because repo semaphore is full
	time.Sleep(100 * time.Millisecond)
	if len(mockBroker.msgQueue) != 1 {
		t.Fatalf("expected second message to remain queued due to local cap, got %d", len(mockBroker.msgQueue))
	}

	// Unblock the first job
	close(jobBlocker)

	// Second job should now be dequeued and start executing
	select {
	case <-jobExecuting:
	case <-time.After(1 * time.Second):
		t.Fatal("timed out waiting for second job to start executing")
	}
}

// TestRepoWorker_DispatchJob_CompleteOnCanceledContext verifies that when ctx is canceled,
// CompleteJob is still invoked using context.WithoutCancel with a 15-second timeout.
func TestRepoWorker_DispatchJob_CompleteOnCanceledContext(t *testing.T) {
	resMgr, _ := NewResourceManager(1)

	var completeCalled int32
	var completedCtxErr error
	var completeDeadline time.Duration

	mockRunService := &mockRunServiceClient{
		acquireFn: func(ctx context.Context, runServiceURL, runnerRequestID, billingOwnerID, token string) (*protocol.JobSpecification, error) {
			return &protocol.JobSpecification{PlanID: "plan-1", JobID: "job-1"}, nil
		},
		completeFn: func(ctx context.Context, runServiceURL, token string, req *protocol.CompleteJobRequest) error {
			atomic.AddInt32(&completeCalled, 1)
			completedCtxErr = ctx.Err()
			if deadline, ok := ctx.Deadline(); ok {
				completeDeadline = time.Until(deadline)
			}
			return nil
		},
	}

	worker := &RepoWorker{
		repoAlias:        "test-repo",
		resMgr:           resMgr,
		runServiceClient: mockRunService,
		coordinator: &mockCoordinator{
			executeFn: func(ctx context.Context, job *protocol.JobSpecification, runServiceURL, token string) (*protocol.CompleteJobRequest, error) {
				return &protocol.CompleteJobRequest{Conclusion: "cancelled"}, context.Canceled
			},
		},
		repoSem: make(chan struct{}, 1),
	}

	// Context that is already canceled
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	reqRef := protocol.JobRequestReference{RunnerRequestID: "req-1"}
	_ = worker.dispatchJob(ctx, reqRef)

	if atomic.LoadInt32(&completeCalled) != 1 {
		t.Fatalf("expected CompleteJob to be called once, got %d", completeCalled)
	}

	// context.WithoutCancel must ensure context is not canceled in CompleteJob
	if completedCtxErr != nil {
		t.Fatalf("expected CompleteJob context to be active (WithoutCancel), got err: %v", completedCtxErr)
	}

	// Timeout should be approximately 15 seconds
	if completeDeadline < 10*time.Second || completeDeadline > 16*time.Second {
		t.Fatalf("expected CompleteJob deadline ~15s, got %v", completeDeadline)
	}
}

// TestNewRepoWorker_GracefulCredentialLoading verifies initialization when credentials don't exist
// and when valid config is provided.
func TestNewRepoWorker_GracefulCredentialLoading(t *testing.T) {
	resMgr, _ := NewResourceManager(2)
	tmpDir := t.TempDir()

	repoCfg := config.RepoConfig{
		URL:               "https://github.com/owner/repo-a",
		ConfigDir:         tmpDir, // Empty dir without credentials
		MaxConcurrentJobs: 2,
	}

	worker, err := NewRepoWorker("repo-a", repoCfg, resMgr, nil)
	if err != nil {
		t.Fatalf("expected graceful NewRepoWorker with missing credentials, got error: %v", err)
	}

	if worker == nil {
		t.Fatal("expected non-nil worker")
	}

	if cap(worker.repoSem) != 2 {
		t.Fatalf("expected repoSem capacity 2, got %d", cap(worker.repoSem))
	}

	// Test invalid alias
	_, err = NewRepoWorker("", repoCfg, resMgr, nil)
	if err == nil {
		t.Fatal("expected error for empty alias")
	}

	// Test nil resMgr
	_, err = NewRepoWorker("repo-a", repoCfg, nil, nil)
	if err == nil {
		t.Fatal("expected error for nil resMgr")
	}
}

// TestRepoWorker_StartAndStop verifies the worker start/stop lifecycle.
func TestRepoWorker_StartAndStop(t *testing.T) {
	resMgr, _ := NewResourceManager(1)
	mockBroker := &mockBrokerClient{
		msgQueue: make(chan *protocol.BrokerMessage, 1),
	}

	worker := &RepoWorker{
		repoAlias:    "test-repo",
		resMgr:       resMgr,
		brokerClient: mockBroker,
		repoSem:      make(chan struct{}, 1),
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	pollingCtx, cancelPolling := context.WithCancel(context.Background())
	defer cancelPolling()

	if err := worker.Start(ctx, pollingCtx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	// Cannot start twice
	if err := worker.Start(ctx, pollingCtx); err == nil {
		t.Fatal("expected error starting already running worker")
	}

	// Test that worker.Stop() halts the worker cleanly without requiring external cancelPolling()
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer stopCancel()

	if err := worker.Stop(stopCtx); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
}

// TestRepoWorker_StopDrainsActiveJobs verifies that Stop awaits in-flight job completion
// before calling DeleteSession.
func TestRepoWorker_StopDrainsActiveJobs(t *testing.T) {
	resMgr, _ := NewResourceManager(1)
	msgQueue := make(chan *protocol.BrokerMessage, 1)

	var sessionDeleted bool
	var sessionDeleteMu sync.Mutex
	var jobFinished bool

	mockBroker := &mockBrokerClient{
		msgQueue: msgQueue,
		delFn: func(ctx context.Context) error {
			sessionDeleteMu.Lock()
			defer sessionDeleteMu.Unlock()
			sessionDeleted = true
			if !jobFinished {
				t.Error("DeleteSession was called before in-flight job finished")
			}
			return nil
		},
	}

	jobStarted := make(chan struct{})
	mockCoord := &mockCoordinator{
		executeFn: func(ctx context.Context, job *protocol.JobSpecification, runServiceURL, token string) (*protocol.CompleteJobRequest, error) {
			close(jobStarted)
			time.Sleep(100 * time.Millisecond)
			jobFinished = true
			return &protocol.CompleteJobRequest{PlanID: job.PlanID, JobID: job.JobID, Conclusion: "success"}, nil
		},
	}

	mockRun := &mockRunServiceClient{
		acquireFn: func(ctx context.Context, runServiceURL, runnerRequestID, billingOwnerID, token string) (*protocol.JobSpecification, error) {
			return &protocol.JobSpecification{PlanID: "p1", JobID: "j1"}, nil
		},
	}

	worker := &RepoWorker{
		repoAlias:        "drain-repo",
		resMgr:           resMgr,
		brokerClient:     mockBroker,
		runServiceClient: mockRun,
		coordinator:      mockCoord,
		repoSem:          make(chan struct{}, 1),
	}

	ctx := context.Background()
	pollingCtx := context.Background()

	if err := worker.Start(ctx, pollingCtx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}

	msgQueue <- &protocol.BrokerMessage{
		MessageID:   100,
		MessageType: "RunnerJobRequest",
		Body:        `{"runner_request_id":"req-drain"}`,
	}

	// Wait for job to begin executing
	select {
	case <-jobStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for job to start")
	}

	// Call Stop without canceling pollingCtx first
	stopCtx, cancelStop := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelStop()

	if err := worker.Stop(stopCtx); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}

	sessionDeleteMu.Lock()
	defer sessionDeleteMu.Unlock()
	if !sessionDeleted {
		t.Fatal("expected DeleteSession to be called")
	}
	if !jobFinished {
		t.Fatal("expected job to finish before Stop completed")
	}
}

// TestRepoWorker_DynamicTokenRefresh verifies that dispatchJob fetches updated tokens from brokerClient.
func TestRepoWorker_DynamicTokenRefresh(t *testing.T) {
	resMgr, _ := NewResourceManager(1)
	mockBroker := &mockBrokerClient{
		token: "refreshed-oauth-token-xyz",
	}

	var capturedToken string
	mockRun := &mockRunServiceClient{
		acquireFn: func(ctx context.Context, runServiceURL, runnerRequestID, billingOwnerID, token string) (*protocol.JobSpecification, error) {
			capturedToken = token
			return &protocol.JobSpecification{PlanID: "p1", JobID: "j1"}, nil
		},
	}

	worker := &RepoWorker{
		repoAlias:        "test-repo",
		resMgr:           resMgr,
		brokerClient:     mockBroker,
		runServiceClient: mockRun,
		token:            "initial-stale-token",
		repoSem:          make(chan struct{}, 1),
	}

	ref := protocol.JobRequestReference{
		RunnerRequestID: "req-1",
	}

	err := worker.dispatchJob(context.Background(), ref)
	if err != nil {
		t.Fatalf("dispatchJob failed: %v", err)
	}

	if capturedToken != "refreshed-oauth-token-xyz" {
		t.Fatalf("expected refreshed token, got %q", capturedToken)
	}
}

// TestRepoWorker_PanicAfterAcquireNotifiesCompleteJob verifies that if coordinator panics,
// CompleteJob is still invoked with conclusion="failure".
func TestRepoWorker_PanicAfterAcquireNotifiesCompleteJob(t *testing.T) {
	resMgr, _ := NewResourceManager(1)
	var completedWithFailure bool

	mockRun := &mockRunServiceClient{
		acquireFn: func(ctx context.Context, runServiceURL, runnerRequestID, billingOwnerID, token string) (*protocol.JobSpecification, error) {
			return &protocol.JobSpecification{PlanID: "plan-panic", JobID: "job-panic"}, nil
		},
		completeFn: func(ctx context.Context, runServiceURL, token string, req *protocol.CompleteJobRequest) error {
			if req.Conclusion == "failure" && req.JobID == "job-panic" {
				completedWithFailure = true
			}
			return nil
		},
	}

	mockCoord := &mockCoordinator{
		executeFn: func(ctx context.Context, job *protocol.JobSpecification, runServiceURL, token string) (*protocol.CompleteJobRequest, error) {
			panic("coordinator crashed during execution")
		},
	}

	worker := &RepoWorker{
		repoAlias:        "test-repo",
		resMgr:           resMgr,
		runServiceClient: mockRun,
		coordinator:      mockCoord,
		repoSem:          make(chan struct{}, 1),
	}

	ref := protocol.JobRequestReference{
		RunnerRequestID: "req-panic",
	}

	err := worker.executeWithGuards(context.Background(), ref, func() error {
		return worker.dispatchJob(context.Background(), ref)
	})

	if err == nil {
		t.Fatal("expected panic error")
	}

	if !completedWithFailure {
		t.Fatal("expected CompleteJob with conclusion='failure' to be delivered on coordinator panic")
	}
}

func TestRepoWorker_CamelCaseJobRequestReference(t *testing.T) {
	resMgr, err := NewResourceManager(1)
	if err != nil {
		t.Fatalf("NewResourceManager failed: %v", err)
	}

	mockBroker := &mockBrokerClient{
		msgQueue: make(chan *protocol.BrokerMessage, 1),
	}

	type capturedAcquire struct {
		url   string
		reqID string
		bill  string
	}
	acquiredCh := make(chan capturedAcquire, 1)
	mockRun := &mockRunServiceClient{
		acquireFn: func(ctx context.Context, runServiceURL, runnerRequestID, billingOwnerID, token string) (*protocol.JobSpecification, error) {
			acquiredCh <- capturedAcquire{
				url:   runServiceURL,
				reqID: runnerRequestID,
				bill:  billingOwnerID,
			}
			return &protocol.JobSpecification{PlanID: "p1", JobID: "j1"}, nil
		},
	}

	worker := &RepoWorker{
		repoAlias:        "camel-repo",
		resMgr:           resMgr,
		brokerClient:     mockBroker,
		runServiceClient: mockRun,
		coordinator:      &mockCoordinator{},
		repoSem:          make(chan struct{}, 1),
	}

	ctx := context.Background()
	pollingCtx, cancelPoll := context.WithCancel(context.Background())
	defer cancelPoll()

	if err := worker.Start(ctx, pollingCtx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer stopCancel()
		_ = worker.Stop(stopCtx)
	}()

	mockBroker.msgQueue <- &protocol.BrokerMessage{
		MessageID:   42,
		MessageType: "RunnerJobRequest",
		Body:        `{"runnerRequestId":"req-camel-1","runServiceUrl":"https://run.example.com","billingOwnerId":"bill-camel"}`,
	}

	select {
	case got := <-acquiredCh:
		if got.reqID != "req-camel-1" {
			t.Fatalf("expected runnerRequestID 'req-camel-1', got %q", got.reqID)
		}
		if got.url != "https://run.example.com" {
			t.Fatalf("expected runServiceURL 'https://run.example.com', got %q", got.url)
		}
		if got.bill != "bill-camel" {
			t.Fatalf("expected billingOwnerID 'bill-camel', got %q", got.bill)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for AcquireJob")
	}
}

func TestRepoWorker_DispatchJob_AckFailureSkipsAcquire(t *testing.T) {
	rm, err := NewResourceManager(1)
	if err != nil {
		t.Fatalf("NewResourceManager: %v", err)
	}
	w, err := NewRepoWorker("test-ack", config.RepoConfig{Driver: "host"}, rm, nil)
	if err != nil {
		t.Fatalf("NewRepoWorker: %v", err)
	}
	defer func() { _ = w.Close() }()

	ackErr := errors.New("broker ack failed")
	broker := &mockBrokerClient{
		ackFn: func(ctx context.Context, id string) error {
			return ackErr
		},
	}
	acquireCalled := false
	runCli := &mockRunServiceClient{
		acquireFn: func(ctx context.Context, runServiceURL, runnerRequestID, billingOwnerID, token string) (*protocol.JobSpecification, error) {
			acquireCalled = true
			return nil, nil
		},
	}
	w.SetBrokerClient(broker)
	w.SetRunServiceClient(runCli)

	err = w.dispatchJob(context.Background(), protocol.JobRequestReference{RunnerRequestID: "req-1"})
	if !errors.Is(err, ackErr) {
		t.Fatalf("expected ack error %v, got %v", ackErr, err)
	}
	if acquireCalled {
		t.Fatal("AcquireJob must not run when AcknowledgeMessage fails")
	}
}

// jobsFake runs one job per message and keeps each running until the test finishes it.
type jobsFake struct {
	mockRunServiceClient
	mu        sync.Mutex
	finish    map[string]chan struct{}
	started   chan string
	ctxs      map[string]context.Context
	completed map[string]string // job ID -> conclusion
}

func newJobsFake() *jobsFake {
	f := &jobsFake{
		finish:    map[string]chan struct{}{},
		started:   make(chan string, 8),
		ctxs:      map[string]context.Context{},
		completed: map[string]string{},
	}
	f.acquireFn = func(_ context.Context, _, ref, _, _ string) (*protocol.JobSpecification, error) {
		return &protocol.JobSpecification{PlanID: "plan-" + ref, JobID: ref}, nil
	}
	f.completeFn = func(_ context.Context, _, _ string, req *protocol.CompleteJobRequest) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.completed[req.JobID] = req.Conclusion
		return nil
	}
	return f
}

func (f *jobsFake) end(id string) chan struct{} {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.finish[id] == nil {
		f.finish[id] = make(chan struct{})
	}
	return f.finish[id]
}

func (f *jobsFake) conclusion(id string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.completed[id]
}

func (f *jobsFake) ExecuteJob(ctx context.Context, job *protocol.JobSpecification, _, _ string) (*protocol.CompleteJobRequest, error) {
	f.mu.Lock()
	f.ctxs[job.JobID] = ctx
	f.mu.Unlock()
	f.started <- job.JobID
	select {
	case <-f.end(job.JobID):
		return &protocol.CompleteJobRequest{JobID: job.JobID, Conclusion: "success"}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (f *jobsFake) waitStarted(t *testing.T, id string) {
	t.Helper()
	select {
	case got := <-f.started:
		require.Equal(t, id, got)
	case <-time.After(5 * time.Second):
		t.Fatalf("job %s did not start", id)
	}
}

func jobMessage(ref string) *protocol.BrokerMessage {
	return &protocol.BrokerMessage{MessageID: 1, MessageType: "RunnerJobRequest", Body: `{"runner_request_id":"` + ref + `"}`}
}

// startWorker starts a worker that takes up to repoMax jobs, and stops it when the test ends.
func startWorker(t *testing.T, resMgr *ResourceManager, repoMax int, jobs *jobsFake) (*RepoWorker, *mockBrokerClient) {
	t.Helper()
	broker := &mockBrokerClient{
		msgQueue:  make(chan *protocol.BrokerMessage, 8),
		busyQueue: make(chan *protocol.BrokerMessage, 8),
	}
	w := &RepoWorker{
		repoAlias:        "repo",
		resMgr:           resMgr,
		brokerClient:     broker,
		runServiceClient: jobs,
		coordinator:      jobs,
		repoSem:          make(chan struct{}, repoMax),
	}
	ctx, cancel := context.WithCancel(context.Background())
	require.NoError(t, w.Start(ctx, context.Background()))
	t.Cleanup(func() {
		cancel()
		stopCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
		defer stop()
		assert.NoError(t, w.Stop(stopCtx))
	})
	return w, broker
}

func waitStatus(t *testing.T, b *mockBrokerClient, want protocol.RunnerStatus) {
	t.Helper()
	require.Eventually(t, func() bool { _, s := b.polls(); return s == want }, 5*time.Second, time.Millisecond, "poll with %s", want)
}

func newTestResources(t *testing.T, max int) *ResourceManager {
	t.Helper()
	resMgr, err := NewResourceManager(max)
	require.NoError(t, err)
	return resMgr
}

func gateCounts(resMgr *ResourceManager) []int {
	active, polling := resMgr.gate.Hold(time.Minute)
	return []int{active, polling}
}

func TestRepoWorker_PollsBusyDuringJob(t *testing.T) {
	jobs := newJobsFake()
	_, broker := startWorker(t, newTestResources(t, 1), 1, jobs)

	broker.msgQueue <- jobMessage("job-1")
	jobs.waitStarted(t, "job-1")
	waitStatus(t, broker, protocol.StatusBusy)

	close(jobs.end("job-1"))
	waitStatus(t, broker, protocol.StatusOnline)
}

func TestRepoWorker_OtherRepoUsesLastSlot(t *testing.T) {
	resMgr := newTestResources(t, 1)
	jobs := newJobsFake()
	_, busy := startWorker(t, resMgr, 1, jobs)
	_, idle := startWorker(t, resMgr, 1, jobs)
	waitStatus(t, idle, protocol.StatusOnline)

	busy.msgQueue <- jobMessage("job-1")
	jobs.waitStarted(t, "job-1")
	waitStatus(t, idle, protocol.StatusBusy)

	close(jobs.end("job-1"))
	waitStatus(t, idle, protocol.StatusOnline)
}

func TestRepoWorker_JobDespiteBusyWaitsForSlot(t *testing.T) {
	resMgr := newTestResources(t, 1)
	jobs := newJobsFake()
	_, broker := startWorker(t, resMgr, 1, jobs)

	broker.msgQueue <- jobMessage("job-1")
	jobs.waitStarted(t, "job-1")
	waitStatus(t, broker, protocol.StatusBusy)
	before, _ := broker.polls()
	broker.busyQueue <- jobMessage("job-2")
	require.Eventually(t, func() bool { n, _ := broker.polls(); return n > before }, 5*time.Second, time.Millisecond, "polls on while a job waits")
	require.Eventually(t, func() bool { return assert.ObjectsAreEqual([]int{2, 1}, gateCounts(resMgr)) }, 5*time.Second, time.Millisecond, "the waiting job counts as active")
	assert.Empty(t, jobs.started)
	resMgr.gate.Release()

	// GitHub may repeat a message that is not acknowledged yet; it is still one job.
	before, _ = broker.polls()
	repeatedAt := time.Now()
	broker.busyQueue <- jobMessage("job-2")
	require.Eventually(t, func() bool { n, _ := broker.polls(); return n > before }, 5*time.Second, time.Millisecond)
	assert.Greater(t, time.Since(repeatedAt), protocol.RepeatedMessagePause/2, "a repeated message must not lead to polls without a pause")
	assert.Equal(t, []int{2, 1}, gateCounts(resMgr))
	resMgr.gate.Release()

	close(jobs.end("job-1"))
	jobs.waitStarted(t, "job-2")
	close(jobs.end("job-2"))
}

// Hold rule 2: under a hold only a worker with a running job polls, and always with Busy.
func TestRepoWorker_HoldPollsBusyOnlyWithOwnJob(t *testing.T) {
	resMgr := newTestResources(t, 3)
	jobs := newJobsFake()
	_, working := startWorker(t, resMgr, 2, jobs)
	_, idle := startWorker(t, resMgr, 1, jobs)

	working.msgQueue <- jobMessage("job-1")
	jobs.waitStarted(t, "job-1")
	require.Eventually(t, func() bool { n, _ := working.polls(); return n == 2 }, 5*time.Second, time.Millisecond)
	waitStatus(t, idle, protocol.StatusOnline)
	idlePolls, _ := idle.polls()

	resMgr.gate.Hold(time.Minute)
	resMgr.NotifyChanged() // wakes both; a slot is still free

	waitStatus(t, working, protocol.StatusBusy)
	require.Eventually(t, func() bool { return assert.ObjectsAreEqual([]int{1, 1}, gateCounts(resMgr)) }, 5*time.Second, time.Millisecond, "one job, one poll")
	time.Sleep(20 * time.Millisecond)
	n, _ := idle.polls()
	assert.Equal(t, idlePolls, n, "no poll without a running job")

	close(jobs.end("job-1"))
	resMgr.gate.Release()
}

// Hold rule 3: a hold does not end an open poll.
func TestRepoWorker_HoldKeepsOpenPoll(t *testing.T) {
	resMgr := newTestResources(t, 1)
	_, broker := startWorker(t, resMgr, 1, newJobsFake())
	waitStatus(t, broker, protocol.StatusOnline)

	resMgr.gate.Hold(time.Minute)
	time.Sleep(50 * time.Millisecond)
	assert.Equal(t, []int{0, 1}, gateCounts(resMgr))
	n, _ := broker.polls()
	assert.Equal(t, 1, n)
	resMgr.gate.Release()
}

// Hold rule 4: the end of the last job ends the Busy poll, and no new one starts.
func TestRepoWorker_HoldEndsBusyPollAfterLastJob(t *testing.T) {
	resMgr := newTestResources(t, 1)
	jobs := newJobsFake()
	_, broker := startWorker(t, resMgr, 1, jobs)

	broker.msgQueue <- jobMessage("job-1")
	jobs.waitStarted(t, "job-1")
	waitStatus(t, broker, protocol.StatusBusy)
	assert.Equal(t, []int{1, 1}, gateCounts(resMgr))
	before, _ := broker.polls()

	close(jobs.end("job-1"))
	require.Eventually(t, func() bool { return assert.ObjectsAreEqual([]int{0, 0}, gateCounts(resMgr)) }, 5*time.Second, time.Millisecond)
	time.Sleep(50 * time.Millisecond)
	n, _ := broker.polls()
	assert.Equal(t, before, n)

	resMgr.gate.Release()
	waitStatus(t, broker, protocol.StatusOnline)
}

func cancelMessage(jobID string) *protocol.BrokerMessage {
	return &protocol.BrokerMessage{MessageID: 9, MessageType: "JobCancellation", Body: `{"jobId":"` + jobID + `","timeout":"00:05:00"}`}
}

func (f *jobsFake) jobErr(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ctxs[id].Err()
}

func waitConclusion(t *testing.T, jobs *jobsFake, id, want string) {
	t.Helper()
	require.Eventually(t, func() bool { return jobs.conclusion(id) == want }, 5*time.Second, time.Millisecond, "%s completes with %s", id, want)
}

func TestRepoWorker_CancelStopsOnlyItsJob(t *testing.T) {
	jobs := newJobsFake()
	_, broker := startWorker(t, newTestResources(t, 2), 2, jobs)
	broker.msgQueue <- jobMessage("job-1")
	jobs.waitStarted(t, "job-1")
	broker.msgQueue <- jobMessage("job-2")
	jobs.waitStarted(t, "job-2")

	broker.busyQueue <- cancelMessage("job-1")
	waitConclusion(t, jobs, "job-1", "cancelled") // also: the fake returns no result, as a cancelled executor may
	assert.NoError(t, jobs.jobErr("job-2"))

	close(jobs.end("job-2"))
	waitConclusion(t, jobs, "job-2", "success")
}

func TestRepoWorker_CancelForUnknownJobIsIgnored(t *testing.T) {
	jobs := newJobsFake()
	_, broker := startWorker(t, newTestResources(t, 1), 1, jobs)
	broker.msgQueue <- cancelMessage("someone-else")
	broker.msgQueue <- jobMessage("job-1")
	jobs.waitStarted(t, "job-1")
	close(jobs.end("job-1"))
	waitConclusion(t, jobs, "job-1", "success")
}
