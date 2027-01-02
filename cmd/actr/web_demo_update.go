package main

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/web"
)

const (
	demoLatest = "0.6.0"
	demoJobs   = 3
	demoWait   = 6 * time.Second
	demoStep   = 1500 * time.Millisecond
)

// demoUpdates plays an update in memory; the state follows from the time since Install.
type demoUpdates struct {
	mu        sync.Mutex
	now       func() time.Time
	policy    web.UpdatePolicy
	checkedAt time.Time
	startedAt time.Time // zero when nothing runs
	whenIdle  bool
	current   string
}

func newDemoUpdateManager() web.UpdateManager { return newDemoUpdates(time.Now) }

func newDemoUpdates(now func() time.Time) *demoUpdates {
	return &demoUpdates{now: now, policy: web.UpdateAsk, checkedAt: now(), current: strings.TrimPrefix(GetVersion(), "v")}
}

func (d *demoUpdates) stateLocked() string {
	if d.startedAt.IsZero() {
		return "idle"
	}
	elapsed := d.now().Sub(d.startedAt)
	if d.whenIdle {
		if elapsed < demoWait {
			return "waiting"
		}
		elapsed -= demoWait
	}
	switch {
	case elapsed < demoStep:
		return "installing"
	case elapsed < 2*demoStep:
		return "restarting"
	}
	d.startedAt, d.current = time.Time{}, demoLatest
	return "idle"
}

func (d *demoUpdates) Status(context.Context) (web.UpdateStatus, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	state := d.stateLocked()
	checked := d.checkedAt
	jobs := demoJobs
	if state == "installing" || state == "restarting" {
		jobs = 0
	}
	return web.UpdateStatus{
		Current:     d.current,
		Latest:      demoLatest,
		Available:   d.current != demoLatest,
		CheckedAt:   &checked,
		ReleaseURL:  "https://github.com/adrijshikhar/actr/releases", // demoLatest has no page of its own
		State:       state,
		JobsRunning: jobs,
		Command:     "brew upgrade --cask actr",
		Policy:      d.policy,
	}, nil
}

func (d *demoUpdates) Check(ctx context.Context) (web.UpdateStatus, error) {
	d.mu.Lock()
	d.checkedAt = d.now()
	d.mu.Unlock()
	return d.Status(ctx)
}

func (d *demoUpdates) Install(_ context.Context, whenIdle bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	switch {
	case d.stateLocked() != "idle":
		return web.ErrUpdateBusy
	case d.current == demoLatest:
		return web.ErrUpdateNone
	}
	d.startedAt, d.whenIdle = d.now(), whenIdle
	return nil
}

func (d *demoUpdates) Cancel(context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stateLocked() != "waiting" {
		return web.ErrUpdateNoCancel
	}
	d.startedAt = time.Time{}
	return nil
}

func (d *demoUpdates) SetPolicy(_ context.Context, policy web.UpdatePolicy) error {
	if policy != web.UpdateAsk && policy != web.UpdateIdle && policy != web.UpdateNightly {
		return web.ErrUpdatePolicy
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.policy = policy
	return nil
}
