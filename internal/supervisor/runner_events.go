package supervisor

import (
	"context"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/runnerlog"
)

// WithRunnerEvents attaches the daemon's recorder before Start.
func (s *Supervisor) WithRunnerEvents(events *runnerlog.Recorder) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runnerEvents = events
	for _, worker := range s.workers {
		worker.runnerEvents = events
	}
}

func (w *RepoWorker) runnerName() string {
	_, _, name, _, _ := w.getConnectionInfo()
	if name == "" {
		return w.repoAlias
	}
	return name
}

func (w *RepoWorker) connectBroker(ctx context.Context, broker BrokerClientInterface, recreating bool) bool {
	_, _, name, agentID, poolID := w.getConnectionInfo()
	if broker == nil || name == "" {
		return false
	}
	if err := broker.CreateSession(ctx, name, agentID, poolID); err != nil {
		if recreating {
			logger.Warn("failed to recreate broker session", "repo", w.repoAlias, "error", err)
		} else {
			logger.Error("failed to create broker session", "repo", w.repoAlias, "error", err)
		}
		if ctx.Err() == nil {
			w.runnerEvents.ConnectionError(name, err)
		}
		return false
	}
	w.runnerEvents.Connected(name)
	return true
}
