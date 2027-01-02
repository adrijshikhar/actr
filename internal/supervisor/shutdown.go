package supervisor

import (
	"context"
	"time"

	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/logger"
)

const workerWindDownTimeout = 11 * time.Second

func (s *Supervisor) shutdownWorkers(ctx context.Context, cancelJobs context.CancelCauseFunc, drainTimeout, windDownTimeout time.Duration) {
	drainCtx, cancelDrain := context.WithTimeout(context.WithoutCancel(ctx), drainTimeout)
	defer cancelDrain()
	shutdownCtx, cancelShutdown := context.WithTimeout(context.WithoutCancel(ctx), drainTimeout+windDownTimeout)
	defer cancelShutdown()

	for _, worker := range s.Workers() {
		s.drainWg.Add(1)
		go func() {
			defer s.drainWg.Done()
			if err := worker.Stop(drainCtx); err != nil {
				logger.Warn("worker drain timed out", "repo", worker.repoAlias, "error", err)
				if worker.waitForShutdown(shutdownCtx) {
					worker.deleteSession(shutdownCtx)
				}
			}
			if err := worker.Close(); err != nil {
				logger.Warn("failed to close worker resources", "repo", worker.repoAlias, "error", err)
			}
		}()
	}

	done := make(chan struct{})
	go func() {
		s.drainWg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-drainCtx.Done():
	}
	cancelJobs(engine.ErrDaemonShutdown)

	select {
	case <-done:
	case <-shutdownCtx.Done():
		logger.Warn("worker shutdown timed out")
	}
}
