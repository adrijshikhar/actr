package runnerlog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/protocol"
)

// Store writes events which have already been masked by the recorder.
type Store interface {
	RecordRunnerEvent(context.Context, history.RunnerEvent) (repeated bool, err error)
	PruneRunnerEvents(context.Context, time.Time) error
}

type Recorder struct {
	queue   chan pendingEvent
	done    chan struct{}
	cancel  context.CancelFunc
	mu      sync.Mutex
	closed  bool
	dropped atomic.Uint64
}

type pendingEvent struct {
	history.RunnerEvent
	connectionIssue bool
}

const (
	connectedMessage = "Connected to GitHub"
	writeBudget      = 250 * time.Millisecond
)

func New(store Store) *Recorder {
	ctx, cancel := context.WithCancel(context.Background())
	r := &Recorder{queue: make(chan pendingEvent, 1024), done: make(chan struct{}), cancel: cancel}
	go r.write(ctx, store)
	return r
}

func (r *Recorder) Close() {
	if r == nil {
		return
	}
	r.mu.Lock()
	if !r.closed {
		r.closed = true
		close(r.queue)
	}
	r.mu.Unlock()

	timer := time.AfterFunc(2*time.Second, r.cancel)
	defer timer.Stop()
	defer r.cancel()
	<-r.done
}

func (r *Recorder) write(ctx context.Context, store Store) {
	defer close(r.done)
	daily := time.NewTicker(24 * time.Hour)
	defer daily.Stop()
	pruneRunnerEvents(ctx, store)

	repeatedConnection := make(map[string]struct{})
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-daily.C:
			pruneRunnerEvents(ctx, store)
		case event, ok := <-r.queue:
			if dropped := r.dropped.Swap(0); dropped > 0 {
				logger.Warn("runner event queue is full", "dropped", dropped)
			}
			if !ok {
				return
			}
			if event.Message == connectedMessage {
				_, repeated := repeatedConnection[event.Runner]
				delete(repeatedConnection, event.Runner)
				if repeated {
					continue
				}
			}
			writeCtx, cancel := context.WithTimeout(ctx, writeBudget)
			repeated, err := store.RecordRunnerEvent(writeCtx, event.RunnerEvent)
			cancel()
			if err != nil {
				logger.Warn("failed to record runner event", "error", err)
			}
			if event.connectionIssue {
				if repeated && err == nil {
					repeatedConnection[event.Runner] = struct{}{}
				} else {
					delete(repeatedConnection, event.Runner)
				}
			}
		}
	}
}

func pruneRunnerEvents(ctx context.Context, store Store) {
	pruneCtx, cancel := context.WithTimeout(ctx, writeBudget)
	defer cancel()
	if err := store.PruneRunnerEvents(pruneCtx, time.Now()); err != nil {
		logger.Warn("failed to prune runner events", "error", err)
	}
}

func (r *Recorder) enqueue(event pendingEvent) {
	if r == nil {
		return
	}
	event.At = time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed {
		return
	}
	select {
	case r.queue <- event:
	default:
		r.dropped.Add(1)
	}
}

func (r *Recorder) Info(runner, message string) {
	r.enqueue(pendingEvent{RunnerEvent: history.RunnerEvent{Level: "info", Runner: runner, Message: message}})
}

func (r *Recorder) Connected(runner string) {
	r.Info(runner, connectedMessage)
}

func (r *Recorder) SessionClosed(runner string) {
	r.enqueue(pendingEvent{RunnerEvent: history.RunnerEvent{
		Level: "warning", Runner: runner, Message: "GitHub closed the session, connecting again",
	}, connectionIssue: true})
}

func (r *Recorder) ConnectionError(runner string, err error) {
	r.problem(runner, "Cannot reach GitHub", err, true)
}

func (r *Recorder) JobError(runner string, err error) {
	r.problem(runner, "Could not take the job", err, false)
}

func (r *Recorder) RunnerError(runner string, err error) {
	r.problem(runner, "The runner did not start", err, false)
}

func (r *Recorder) problem(runner, message string, err error, connectionIssue bool) {
	r.enqueue(pendingEvent{RunnerEvent: history.RunnerEvent{
		Level: "error", Runner: runner, Message: message + ": " + shortReason(err),
	}, connectionIssue: connectionIssue})
}

// Error strings and HTTP bodies may include arbitrary credentials and addresses.
func shortReason(err error) string {
	var status *protocol.HTTPStatusError
	switch {
	case errors.As(err, &status):
		return fmt.Sprintf("HTTP %d", status.StatusCode)
	case errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(err, syscall.ECONNRESET):
		return "connection reset"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	}
	for cause := err; cause != nil; cause = errors.Unwrap(cause) {
		switch cause.Error() {
		case "net/http: TLS handshake timeout", "TLS handshake timeout":
			return "TLS handshake timeout"
		case "connection reset by peer", "connection reset":
			return "connection reset"
		}
	}
	if errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err) {
		return "request timed out"
	}
	return "request failed"
}

func (r *Recorder) RecoveredRuns(count int) {
	if count == 1 {
		r.enqueue(pendingEvent{RunnerEvent: history.RunnerEvent{
			Level: "warning", Runner: "daemon", Message: "1 run was interrupted when the daemon stopped",
		}})
	} else if count > 1 {
		r.enqueue(pendingEvent{RunnerEvent: history.RunnerEvent{
			Level: "warning", Runner: "daemon", Message: fmt.Sprintf("%d runs were interrupted when the daemon stopped", count),
		}})
	}
}

// Job records the start and returns a function that records the job's conclusion.
func (r *Recorder) Job(runner string, job *protocol.JobSpecification, token string) func(*protocol.CompleteJobRequest) {
	if r == nil || job == nil {
		return func(*protocol.CompleteJobRequest) {}
	}

	jobID, name := engine.MaskedRunnerJobLabel(job, token)
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		name = jobID
	}
	start := time.Now()
	r.enqueue(pendingEvent{RunnerEvent: history.RunnerEvent{
		Level: "info", Runner: runner, RunID: jobID, Message: "Job started: " + name,
	}})

	return func(completion *protocol.CompleteJobRequest) {
		conclusion := "failed"
		if completion != nil {
			switch {
			case completion.Interrupted:
				conclusion = "interrupted"
			case completion.Conclusion == "success", completion.Conclusion == "succeeded":
				conclusion = "succeeded"
			case completion.Conclusion == "cancelled", completion.Conclusion == "canceled":
				conclusion = "cancelled"
			case completion.Conclusion == "interrupted":
				conclusion = "interrupted"
			}
		}
		r.enqueue(pendingEvent{RunnerEvent: history.RunnerEvent{
			Level: "info", Runner: runner, RunID: jobID,
			Message: fmt.Sprintf("Job finished: %s, %s after %s", name, conclusion, time.Since(start).Round(time.Second)),
		}})
	}
}
