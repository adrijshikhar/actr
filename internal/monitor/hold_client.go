package monitor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
)

const (
	defaultHoldTTL           = 60 * time.Second
	defaultHoldRenewInterval = 20 * time.Second
	defaultHoldCallTimeout   = 2 * time.Second
)

var (
	// ErrDaemonBusy indicates the daemon currently has active jobs running.
	ErrDaemonBusy = errors.New("daemon has active jobs running")
	// ErrDaemonLocked indicates the daemon lock is held while the monitor socket is unreachable.
	ErrDaemonLocked = errors.New("daemon lock is held while monitor socket is unreachable")
	// ErrDaemonUnknown indicates daemon job state could not be verified.
	ErrDaemonUnknown = errors.New("cannot verify daemon job state")
)

// DaemonBusyError reports how many active jobs prevented acquiring a maintenance hold.
type DaemonBusyError struct {
	ActiveJobs int
}

func (e *DaemonBusyError) Error() string {
	return fmt.Sprintf("daemon has %d active job(s) running", e.ActiveJobs)
}

func (e *DaemonBusyError) Unwrap() error {
	return ErrDaemonBusy
}

// HoldOptions configures AcquireDaemonHold.
type HoldOptions struct {
	SockPath      string
	Client        *Client
	HoldTTL       time.Duration
	RenewInterval time.Duration
	CallTimeout   time.Duration
	DaemonLocked  func() (bool, error)
}

// IsMonitorUnreachable reports whether err indicates the monitor socket is missing or refusing connections.
func IsMonitorUnreachable(err error) bool {
	return errors.Is(err, fs.ErrNotExist) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.Errno(10061))
}

// AcquireDaemonHold ensures no daemon jobs are running, acquires a job hold on the
// daemon, re-verifies zero active jobs, and starts a background goroutine renewing
// the hold until the returned release function is called.
func AcquireDaemonHold(ctx context.Context, opts HoldOptions) (func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ttl := opts.HoldTTL
	if ttl <= 0 {
		ttl = defaultHoldTTL
	}
	renewInterval := opts.RenewInterval
	if renewInterval <= 0 {
		renewInterval = defaultHoldRenewInterval
	}
	callTimeout := opts.CallTimeout
	if callTimeout <= 0 {
		callTimeout = defaultHoldCallTimeout
	}

	client := opts.Client
	if client == nil && opts.SockPath != "" {
		client = NewClient(opts.SockPath)
	}
	if opts.SockPath != "" {
		if _, err := os.Lstat(opts.SockPath); errors.Is(err, fs.ErrNotExist) {
			if err := ensureDaemonUnlocked(opts.DaemonLocked); err != nil {
				return nil, err
			}
			return func() {}, nil
		}
	}
	if client == nil {
		if err := ensureDaemonUnlocked(opts.DaemonLocked); err != nil {
			return nil, err
		}
		return func() {}, nil
	}

	snapCtx, cancel := context.WithTimeout(ctx, callTimeout)
	snap, err := client.GetSnapshot(snapCtx)
	cancel()
	if err != nil {
		if IsMonitorUnreachable(err) {
			if lockErr := ensureDaemonUnlocked(opts.DaemonLocked); lockErr != nil {
				return nil, lockErr
			}
			return func() {}, nil
		}
		return nil, fmt.Errorf("%w: %w", ErrDaemonUnknown, err)
	}
	if snap != nil && len(snap.ActiveJobs) > 0 {
		return nil, &DaemonBusyError{ActiveJobs: len(snap.ActiveJobs)}
	}

	holdCtx, holdCancel := context.WithTimeout(ctx, callTimeout)
	active, _, holdErr := client.SetHold(holdCtx, ttl)
	holdCancel()
	if holdErr != nil {
		if errors.Is(holdErr, ErrHoldUnsupported) {
			return func() {}, nil
		}
		return nil, fmt.Errorf("hold daemon before maintenance: %w", holdErr)
	}

	releaseImmediate := func() {
		relCtx, relCancel := context.WithTimeout(context.Background(), callTimeout)
		defer relCancel()
		_ = client.ReleaseHold(relCtx)
	}
	if active > 0 {
		releaseImmediate()
		return nil, &DaemonBusyError{ActiveJobs: active}
	}

	recheckCtx, recheckCancel := context.WithTimeout(ctx, callTimeout)
	snap2, err2 := client.GetSnapshot(recheckCtx)
	recheckCancel()
	if err2 != nil {
		releaseImmediate()
		return nil, fmt.Errorf("%w: re-check daemon state: %w", ErrDaemonUnknown, err2)
	}
	if snap2 != nil && len(snap2.ActiveJobs) > 0 {
		releaseImmediate()
		return nil, &DaemonBusyError{ActiveJobs: len(snap2.ActiveJobs)}
	}

	return keepHold(ctx, client, ttl, renewInterval, callTimeout), nil
}

func ensureDaemonUnlocked(daemonLocked func() (bool, error)) error {
	if daemonLocked == nil {
		return nil
	}
	locked, err := daemonLocked()
	if err != nil {
		return fmt.Errorf("%w: check daemon lock: %w", ErrDaemonUnknown, err)
	}
	if locked {
		return ErrDaemonLocked
	}
	return nil
}

func keepHold(ctx context.Context, client *Client, ttl, renewInterval, callTimeout time.Duration) func() {
	renewCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(renewInterval)
		defer ticker.Stop()
		for {
			select {
			case <-renewCtx.Done():
				return
			case <-ticker.C:
				callCtx, cancel := context.WithTimeout(renewCtx, callTimeout)
				_, _, err := client.SetHold(callCtx, ttl)
				cancel()
				if err != nil && renewCtx.Err() == nil {
					logger.Warn("monitor: failed to renew daemon hold", "error", err)
				}
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			stop()
			<-done
			relCtx, relCancel := context.WithTimeout(context.Background(), callTimeout)
			defer relCancel()
			if err := client.ReleaseHold(relCtx); err != nil && !IsMonitorUnreachable(err) {
				logger.Warn("monitor: failed to release daemon hold", "error", err)
			}
		})
	}
}
