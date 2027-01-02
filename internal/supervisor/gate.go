package supervisor

import (
	"context"
	"sync"
	"time"
)

// Gate holds the daemon back from new jobs and counts what can still bring or run one.
// The zero value is open. A hold ends by itself, so a client that dies never blocks jobs.
type Gate struct {
	mu      sync.Mutex
	until   time.Time
	changed chan struct{} // closed when the hold changes
	polling int
	active  int
	onOpen  func()
	timer   *time.Timer // calls onOpen when the hold runs out
}

// OnOpen sets the function to call when a hold ends; nil removes it.
func (g *Gate) OnOpen(f func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.onOpen = f
}

// Hold stops new polls for d and returns the running jobs and the polls still waiting.
func (g *Gate) Hold(d time.Duration) (active, polling int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.until = time.Now().Add(d)
	g.signalLocked()
	g.stopTimerLocked()
	g.timer = time.AfterFunc(d, g.opened)
	return g.active, g.polling
}

// Release ends the hold.
func (g *Gate) Release() {
	g.mu.Lock()
	wasSet := !g.until.IsZero()
	g.until = time.Time{}
	g.signalLocked()
	g.stopTimerLocked()
	g.mu.Unlock()
	if wasSet {
		g.opened()
	}
}

// opened calls onOpen, unless a hold is in force again.
func (g *Gate) opened() {
	g.mu.Lock()
	f, held := g.onOpen, time.Until(g.until) > 0
	g.mu.Unlock() // f takes other locks
	if f != nil && !held {
		f()
	}
}

func (g *Gate) stopTimerLocked() {
	if g.timer != nil {
		g.timer.Stop()
	}
}

// Held reports whether a hold is in force.
func (g *Gate) Held() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return time.Until(g.until) > 0
}

// Wait blocks while a hold is in force.
func (g *Gate) Wait(ctx context.Context) error {
	return g.WaitOr(ctx, nil)
}

// WaitOr is Wait that also returns when wake closes.
func (g *Gate) WaitOr(ctx context.Context, wake <-chan struct{}) error {
	for {
		g.mu.Lock()
		left := time.Until(g.until)
		if left <= 0 {
			g.mu.Unlock()
			return nil
		}
		if g.changed == nil {
			g.changed = make(chan struct{})
		}
		changed := g.changed
		g.mu.Unlock()

		timer := time.NewTimer(left)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-wake:
			timer.Stop()
			return nil
		case <-changed:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// TryEnter counts a poll, unless a hold is in force. Asking and counting are one step.
func (g *Gate) TryEnter() bool {
	return g.TryEnterWhile(nil)
}

// TryEnterWhile counts a poll. A hold refuses it, unless running reports a job of the caller:
// that job must still get its cancel. The caller lowers that number before it calls Finish.
func (g *Gate) TryEnterWhile(running func() bool) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if time.Until(g.until) > 0 && (running == nil || !running()) {
		return false
	}
	g.polling++
	return true
}

// Leave ends a poll. A poll that brought a job turns into a running job in the same step.
func (g *Gate) Leave(gotJob bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.polling--
	if gotJob {
		g.active++
	}
}

// Finish ends a running job.
func (g *Gate) Finish() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.active--
}

func (g *Gate) signalLocked() {
	if g.changed != nil {
		close(g.changed)
		g.changed = nil
	}
}
