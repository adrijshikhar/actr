package monitor

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeHolder struct {
	held     time.Duration
	released bool
}

func (f *fakeHolder) Hold(d time.Duration) (int, int) { f.held = d; return 2, 1 }
func (f *fakeHolder) Release()                        { f.released = true }

func TestHold(t *testing.T) {
	dir := shortSockDir(t)
	sock := filepath.Join(dir, "d.sock")
	srv := NewServer(sock, "r")
	require.NoError(t, srv.Start())
	t.Cleanup(func() { _ = srv.Stop() })
	client, ctx := NewClient(sock), context.Background()

	_, _, err := client.SetHold(ctx, time.Minute)
	assert.ErrorIs(t, err, ErrHoldUnsupported, "no holder looks like an older daemon")

	holder := &fakeHolder{}
	srv.SetHolder(holder)
	active, polling, err := client.SetHold(ctx, time.Minute)
	require.NoError(t, err)
	assert.Equal(t, []int{2, 1}, []int{active, polling})
	assert.Equal(t, time.Minute, holder.held)

	_, _, err = client.SetHold(ctx, time.Hour)
	assert.Error(t, err, "too long")

	require.NoError(t, client.ReleaseHold(ctx))
	assert.True(t, holder.released)
}

// shortSockDir keeps the socket path below the Unix limit.
func shortSockDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "h")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}
