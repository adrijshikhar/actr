package engine

import (
	"context"
	"errors"
	"time"
)

// ErrDaemonShutdown identifies cancellation initiated by the runner daemon.
var ErrDaemonShutdown = errors.New("runner daemon is shutting down")

type daemonJobContextKey struct{}

// WithDaemonJobContext gives daemon cancellation its own cause and keeps polling cancellation separate.
func WithDaemonJobContext(ctx context.Context) (context.Context, context.CancelCauseFunc) {
	jobCtx, cancel := context.WithCancelCause(context.WithoutCancel(ctx))
	return context.WithValue(jobCtx, daemonJobContextKey{}, jobCtx), cancel
}

func IsDaemonShutdown(ctx context.Context) bool {
	return errors.Is(context.Cause(ctx), ErrDaemonShutdown)
}

// JobCompletionContext leaves time to report GitHub's completion after an interrupted job.
func JobCompletionContext(ctx context.Context) (context.Context, context.CancelFunc) {
	timeout := 15 * time.Second
	if IsDaemonShutdown(ctx) {
		timeout = 5 * time.Second
	}
	return context.WithTimeout(context.WithoutCancel(ctx), timeout)
}

func jobCleanupContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if IsDaemonShutdown(ctx) {
		return context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	}
	return detachedStepContext(ctx, 10*time.Second)
}

// detachedStepContext respects daemon interruption while allowing GitHub cancellation handlers.
func detachedStepContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	stepCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), timeout)
	daemonCtx, ok := ctx.Value(daemonJobContextKey{}).(context.Context)
	if !ok {
		return stepCtx, cancel
	}

	stepCtx, interrupt := context.WithCancelCause(stepCtx)
	if IsDaemonShutdown(daemonCtx) {
		interrupt(ErrDaemonShutdown)
	}
	stop := context.AfterFunc(daemonCtx, func() {
		if IsDaemonShutdown(daemonCtx) {
			interrupt(ErrDaemonShutdown)
		}
	})
	return stepCtx, func() {
		stop()
		interrupt(nil)
		cancel()
	}
}
