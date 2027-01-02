package protocol

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync/atomic"
	"time"
)

// RunnerStatus is what a poll tells GitHub about the runner.
type RunnerStatus string

const (
	// StatusOnline asks for jobs.
	StatusOnline RunnerStatus = "Online"
	// StatusBusy keeps the runner online without asking for jobs.
	StatusBusy RunnerStatus = "Busy"
)

// RepeatedMessagePause is the wait before the next poll when GitHub repeats a job request.
const RepeatedMessagePause = time.Second

// StatusFunc returns the current status and a channel that closes at the next possible change.
// An empty status means that no poll is wanted.
type StatusFunc func() (RunnerStatus, <-chan struct{})

// MessageSource is the part of the broker client that a poll needs.
type MessageSource interface {
	GetMessage(ctx context.Context, status RunnerStatus, runnerVersion, os, arch string) (*BrokerMessage, error)
}

// PollMessage polls once. It returns nil, nil if the status changed while it waited.
func PollMessage(ctx context.Context, src MessageSource, status StatusFunc, runnerVersion, os, arch string) (*BrokerMessage, error) {
	current, changed := status()
	if current == "" {
		return nil, nil
	}
	pollCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var restarted atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-pollCtx.Done():
				return
			case <-changed:
			}
			var next RunnerStatus
			if next, changed = status(); next != current {
				restarted.Store(true)
				cancel()
				return
			}
		}
	}()

	msg, err := src.GetMessage(pollCtx, current, runnerVersion, os, arch)
	cancel()
	<-done

	if err != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if restarted.Load() && errors.Is(err, context.Canceled) {
		return nil, nil
	}
	return msg, err
}

// IsJobRequest reports whether the message offers a job.
func (m *BrokerMessage) IsJobRequest() bool {
	return strings.EqualFold(m.MessageType, "RunnerJobRequest") ||
		strings.EqualFold(m.MessageType, "PipelineAgentJobRequest")
}

// CancelledJobID returns the job that a JobCancellation message names.
func (m *BrokerMessage) CancelledJobID() (string, bool) {
	if !strings.EqualFold(m.MessageType, "JobCancellation") {
		return "", false
	}
	var body struct {
		JobID string `json:"jobId"`
	}
	if err := json.Unmarshal([]byte(m.Body), &body); err != nil || body.JobID == "" {
		return "", false
	}
	return body.JobID, true
}
