package monitor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
)

const (
	// maintenanceHold is long enough for a few renames and short enough for a caller that dies.
	maintenanceHold = 30 * time.Second
	holdCallTimeout = 2 * time.Second
)

// ErrDaemonLocked indicates the daemon lock is held while the monitor socket is unreachable.
var ErrDaemonLocked = errors.New("daemon lock is held while monitor socket is unreachable")

// DaemonBusyError reports how many active jobs prevented acquiring a maintenance hold.
type DaemonBusyError struct {
	ActiveJobs int
}

func (e *DaemonBusyError) Error() string {
	return fmt.Sprintf("daemon has %d active job(s) running", e.ActiveJobs)
}

// IsMonitorUnreachable reports whether err indicates the monitor socket is missing or refusing connections.
func IsMonitorUnreachable(err error) bool {
	return errors.Is(err, fs.ErrNotExist) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.Errno(10061))
}

// AcquireDaemonHold makes sure that no job runs and keeps new ones away for the time of a few
// renames. The caller calls release as soon as it has renamed.
func AcquireDaemonHold(ctx context.Context, sockPath string, daemonLocked func() (bool, error)) (release func(), err error) {
	// Asked first: a socket path above the Unix limit fails to dial with another error than "missing".
	if _, err := os.Lstat(sockPath); errors.Is(err, fs.ErrNotExist) {
		return noHoldIfUnlocked(daemonLocked)
	}
	client := NewClient(sockPath)
	callCtx, cancel := context.WithTimeout(ctx, holdCallTimeout)
	defer cancel()

	active, _, err := client.SetHold(callCtx, maintenanceHold)
	switch {
	case err == nil && active > 0:
		releaseHold(client)
		return nil, &DaemonBusyError{ActiveJobs: active}
	case err == nil:
		return func() { releaseHold(client) }, nil
	case errors.Is(err, ErrHoldUnsupported):
		return noHoldIfIdle(callCtx, client)
	case IsMonitorUnreachable(err):
		return noHoldIfUnlocked(daemonLocked)
	}
	return nil, fmt.Errorf("hold daemon before maintenance: %w", err)
}

// noHoldIfIdle is for a daemon that is older than holds.
func noHoldIfIdle(ctx context.Context, client *Client) (func(), error) {
	snap, err := client.GetSnapshot(ctx)
	if err != nil {
		return nil, fmt.Errorf("cannot verify daemon job state: %w", err)
	}
	if len(snap.ActiveJobs) > 0 {
		return nil, &DaemonBusyError{ActiveJobs: len(snap.ActiveJobs)}
	}
	return func() {}, nil
}

// noHoldIfUnlocked is for a socket that is missing or refused: then no daemon may hold the lock.
func noHoldIfUnlocked(daemonLocked func() (bool, error)) (func(), error) {
	locked, err := daemonLocked()
	if err != nil {
		return nil, fmt.Errorf("cannot verify daemon job state: check daemon lock: %w", err)
	}
	if locked {
		return nil, ErrDaemonLocked
	}
	return func() {}, nil
}

func releaseHold(client *Client) {
	// Not the caller's context: the hold must end also when that one is cancelled.
	ctx, cancel := context.WithTimeout(context.Background(), holdCallTimeout)
	defer cancel()
	if err := client.ReleaseHold(ctx); err != nil && !IsMonitorUnreachable(err) {
		logger.Warn("monitor: failed to release daemon hold", "error", err)
	}
}
