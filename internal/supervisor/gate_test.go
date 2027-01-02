package supervisor

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGate_WithoutHoldNeverBlocks(t *testing.T) {
	var g Gate
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.NoError(t, g.Wait(ctx))
	require.True(t, g.TryEnter())
}

func TestGate_HoldCountsPollsAndJobs(t *testing.T) {
	var g Gate
	require.True(t, g.TryEnter())
	require.True(t, g.TryEnter())

	active, polling := g.Hold(time.Minute)
	assert.Equal(t, []int{0, 2}, []int{active, polling})
	assert.False(t, g.TryEnter(), "no new poll while held")

	g.Leave(true) // a job arrived on a request that was already waiting
	g.Leave(false)
	active, polling = g.Hold(time.Minute)
	assert.Equal(t, []int{1, 0}, []int{active, polling})

	g.Finish()
	active, polling = g.Hold(time.Minute)
	assert.Equal(t, []int{0, 0}, []int{active, polling})
}

func TestGate_WaitEndsByReleaseExpiryAndContext(t *testing.T) {
	tests := []struct {
		name    string
		hold    time.Duration
		act     func(g *Gate, cancel context.CancelFunc)
		wantErr bool
	}{
		{"release", time.Minute, func(g *Gate, _ context.CancelFunc) { g.Release() }, false},
		{"expiry", 50 * time.Millisecond, func(*Gate, context.CancelFunc) {}, false},
		{"context", time.Minute, func(_ *Gate, cancel context.CancelFunc) { cancel() }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var g Gate
			g.Hold(tt.hold)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- g.Wait(ctx) }()
			select {
			case err := <-done:
				t.Fatal("Wait returned while held", err)
			case <-time.After(10 * time.Millisecond):
			}
			tt.act(&g, cancel)
			select {
			case err := <-done:
				assert.Equal(t, tt.wantErr, err != nil)
			case <-time.After(2 * time.Second):
				t.Fatal("Wait did not return")
			}
		})
	}
}
