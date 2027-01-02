package engine

import (
	"context"
	"strings"
	"sync"
)

// JobCancels maps running job ids to their cancel functions, so that one job can be stopped.
// The zero value is ready to use.
type JobCancels struct {
	mu   sync.Mutex
	jobs map[string]context.CancelFunc
}

// NewJobCancels returns an empty registry.
func NewJobCancels() *JobCancels { return &JobCancels{} }

// Track returns the context to run the job with. The func removes the entry and frees the context.
func (j *JobCancels) Track(ctx context.Context, jobID string) (context.Context, func()) {
	ctx, cancel := context.WithCancel(ctx)
	id := strings.ToLower(jobID) // a GUID
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.jobs == nil {
		j.jobs = make(map[string]context.CancelFunc)
	}
	j.jobs[id] = cancel
	return ctx, func() {
		j.mu.Lock()
		defer j.mu.Unlock()
		delete(j.jobs, id)
		cancel()
	}
}

// Cancel stops the job. It returns false if the job does not run here.
func (j *JobCancels) Cancel(jobID string) bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	cancel, ok := j.jobs[strings.ToLower(jobID)]
	if ok {
		cancel()
	}
	return ok
}
