package update

import (
	"context"
	"errors"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
)

// holdFor is long enough to survive a few missed renewals and short enough for a dashboard that dies.
const holdFor = 60 * time.Second

// waitIdle holds the daemon back and returns when it has no job and no request that can still bring
// one. The hold stays, renewed, until release is called.
func (m *Manager) waitIdle(ctx context.Context) (release func(), err error) {
	held := false
	giveBack := func() {
		if held {
			m.releaseHold(ctx)
		}
	}
	for ctx.Err() == nil {
		idle, holding := m.askIdle(ctx)
		held = held || holding
		if idle {
			if !held {
				return func() {}, nil
			}
			return m.keepHold(ctx), nil
		}
		select {
		case <-ctx.Done():
		case <-time.After(m.poll):
		}
	}
	giveBack()
	return nil, ctx.Err()
}

// askIdle renews the hold once and reports whether the daemon is idle and whether it holds.
func (m *Manager) askIdle(ctx context.Context) (idle, holding bool) {
	if m.cfg.Daemon == nil {
		return true, false
	}
	callCtx, cancel := context.WithTimeout(ctx, daemonTimeout)
	defer cancel()
	active, polling, err := m.cfg.Daemon.SetHold(callCtx, holdFor)
	switch {
	case err == nil:
		m.setJobs(active)
		return active == 0 && polling == 0, true
	case errors.Is(err, monitor.ErrHoldUnsupported):
		snap, err := m.snapshot(ctx)
		if err != nil {
			return false, false
		}
		m.setJobs(len(snap.ActiveJobs))
		return len(snap.ActiveJobs) == 0, false
	case unreachable(err):
		// A daemon that the service calls running may have no socket; then its jobs are unknown.
		status, err := m.cfg.Service.Status()
		return err == nil && !serviceRuns(status), false
	default:
		logger.Warn("update: daemon did not answer", "error", err)
		return false, false
	}
}

func (m *Manager) keepHold(ctx context.Context) (release func()) {
	renewCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(m.renew)
		defer ticker.Stop()
		for {
			select {
			case <-renewCtx.Done():
				return
			case <-ticker.C:
				// After the restart the new daemon has no hold; renewing it would block its jobs.
				if m.currentState() == stateRestarting {
					return
				}
				callCtx, cancel := context.WithTimeout(renewCtx, daemonTimeout)
				if _, _, err := m.cfg.Daemon.SetHold(callCtx, holdFor); err != nil && renewCtx.Err() == nil {
					logger.Warn("update: failed to renew the hold", "error", err)
				}
				cancel()
			}
		}
	}()
	return func() {
		stop()
		<-done
		m.releaseHold(ctx)
	}
}

func (m *Manager) releaseHold(ctx context.Context) {
	callCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), daemonTimeout)
	defer cancel()
	// The hold ends by itself, so a failure only delays new jobs.
	if err := m.cfg.Daemon.ReleaseHold(callCtx); err != nil && !unreachable(err) {
		logger.Warn("update: failed to release the hold", "error", err)
	}
}

func (m *Manager) setJobs(n int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.jobs = n
}

func (m *Manager) currentState() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state
}
