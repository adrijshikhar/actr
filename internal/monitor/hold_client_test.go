package monitor

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type countingHolder struct {
	active, polling int
	held            []time.Duration
	released        int
}

func (h *countingHolder) Hold(d time.Duration) (int, int) {
	h.held = append(h.held, d)
	return h.active, h.polling
}
func (h *countingHolder) Release() { h.released++ }

func unlocked() (bool, error) { return false, nil }

// holdServer starts a daemon socket; a nil holder is a daemon older than holds.
func holdServer(t *testing.T, holder Holder, runningJobs int) (sock string) {
	t.Helper()
	sock = filepath.Join(shortSockDir(t), "d.sock")
	srv := NewServer(sock, "r")
	if holder != nil {
		srv.SetHolder(holder)
	}
	require.NoError(t, srv.Start())
	t.Cleanup(func() { _ = srv.Stop() })
	for range runningJobs {
		srv.Publish(Event{Type: EventJobStart, JobID: "j", Job: &JobInfo{ID: "j", Name: "build", Status: StatusRunning, StartedAt: time.Now()}})
	}
	require.Eventually(t, func() bool {
		snap, err := NewClient(sock).GetSnapshot(context.Background())
		return err == nil && len(snap.ActiveJobs) == runningJobs
	}, time.Second, 10*time.Millisecond)
	return sock
}

func TestAcquireDaemonHold(t *testing.T) {
	t.Run("holds once for 30 s and releases", func(t *testing.T) {
		h := &countingHolder{polling: 1}
		release, err := AcquireDaemonHold(context.Background(), holdServer(t, h, 0), unlocked)
		require.NoError(t, err)
		assert.Equal(t, []time.Duration{30 * time.Second}, h.held)
		assert.Zero(t, h.released)
		release()
		assert.Equal(t, 1, h.released)
	})
	t.Run("running jobs release the hold", func(t *testing.T) {
		h := &countingHolder{active: 2}
		_, err := AcquireDaemonHold(context.Background(), holdServer(t, h, 0), unlocked)
		var busy *DaemonBusyError
		require.ErrorAs(t, err, &busy)
		assert.Equal(t, 2, busy.ActiveJobs)
		assert.Equal(t, 1, h.released)
	})
	t.Run("a daemon without holds is asked for its jobs", func(t *testing.T) {
		release, err := AcquireDaemonHold(context.Background(), holdServer(t, nil, 0), unlocked)
		require.NoError(t, err)
		release()

		_, err = AcquireDaemonHold(context.Background(), holdServer(t, nil, 1), unlocked)
		var busy *DaemonBusyError
		require.ErrorAs(t, err, &busy)
		assert.Equal(t, 1, busy.ActiveJobs)
	})
	t.Run("no socket checks the lock", func(t *testing.T) {
		sock := filepath.Join(t.TempDir(), "d.sock")
		release, err := AcquireDaemonHold(context.Background(), sock, unlocked)
		require.NoError(t, err)
		release()
		_, err = AcquireDaemonHold(context.Background(), sock, func() (bool, error) { return true, nil })
		assert.ErrorIs(t, err, ErrDaemonLocked)
		_, err = AcquireDaemonHold(context.Background(), sock, func() (bool, error) { return false, http.ErrBodyNotAllowed })
		assert.ErrorIs(t, err, http.ErrBodyNotAllowed)
	})
	t.Run("another failed hold is an error", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, err := AcquireDaemonHold(ctx, holdServer(t, &countingHolder{}, 0), unlocked)
		require.ErrorIs(t, err, context.Canceled)
	})
}
