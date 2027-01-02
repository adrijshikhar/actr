package supervisor

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/adrijshikhar/actr/internal/engine"
)

var (
	// ErrMaintenanceBusy is returned when maintenance is requested while jobs are active or reserved.
	ErrMaintenanceBusy = errors.New("cannot enter maintenance while jobs are active or reserved")
	// ErrMaintenanceActive is returned when maintenance is already in progress.
	ErrMaintenanceActive = errors.New("maintenance already in progress")
)

// Permit represents an acquired execution slot that must be released upon job completion.
type Permit interface {
	Release()
}

// Reservation represents a pre-flight capacity reservation before polling the broker.
// Call Activate once a job is received to promote it to an active execution Permit,
// or Release if polling fails or returns no job.
type Reservation interface {
	Activate() Permit
	Release()
}

type permit struct {
	rm   *ResourceManager
	once sync.Once
}

func (p *permit) Release() {
	p.once.Do(func() {
		if p.rm != nil {
			p.rm.releaseActive()
		}
	})
}

type reservation struct {
	rm   *ResourceManager
	once sync.Once
	p    *permit
}

func (rv *reservation) Activate() Permit {
	rv.once.Do(func() {
		rv.rm.promoteReservation()
		rv.p = &permit{rm: rv.rm}
	})
	if rv.p == nil {
		return &permit{}
	}
	return rv.p
}

func (rv *reservation) Release() {
	rv.once.Do(func() {
		rv.rm.releaseReservation()
	})
}

// ResourceManager limits global host job concurrency using mutex-guarded counters
// and broadcast signaling channels to support dynamic resizing.
type ResourceManager struct {
	mu           sync.Mutex
	maxJobs      int
	activeJobs   int
	reservedJobs int
	maintaining  bool
	waitCh       chan struct{}
	notifyCh     chan struct{}
	gate         Gate              // shared by all workers, also across reloads
	cancels      engine.JobCancels // shared too: a cancel can arrive at the worker that replaced the job's one
}

// NewResourceManager initializes a new concurrency manager with the specified limit.
func NewResourceManager(maxConcurrentJobs int) (*ResourceManager, error) {
	if maxConcurrentJobs <= 0 {
		return nil, fmt.Errorf("maxConcurrentJobs must be >= 1, got %d", maxConcurrentJobs)
	}
	r := &ResourceManager{
		maxJobs:  maxConcurrentJobs,
		waitCh:   make(chan struct{}),
		notifyCh: make(chan struct{}, 1),
	}
	r.gate.OnOpen(r.NotifyChanged)
	return r, nil
}

// Acquire blocks until an active execution slot is available or ctx is canceled.
func (r *ResourceManager) Acquire(ctx context.Context) (Permit, error) {
	if err := r.waitAndClaim(ctx, false); err != nil {
		return nil, err
	}
	return &permit{rm: r}, nil
}

// Reserve blocks until capacity is available and reserves a slot without counting it
// as an active executing job until Activate() is called.
func (r *ResourceManager) Reserve(ctx context.Context) (Reservation, error) {
	if err := r.waitAndClaim(ctx, true); err != nil {
		return nil, err
	}
	return &reservation{rm: r}, nil
}

// TryAcquire takes an execution slot if one is free. It never blocks.
func (r *ResourceManager) TryAcquire() (Permit, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.hasCapacityLocked() {
		return nil, false
	}
	r.activeJobs++
	r.signalLocked()
	return &permit{rm: r}, true
}

// HasCapacity reports whether a slot is free.
func (r *ResourceManager) HasCapacity() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.hasCapacityLocked()
}

// Changed returns a channel that closes at the next acquire, release or resize.
func (r *ResourceManager) Changed() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.waitCh
}

// NotifyChanged closes that channel, for slots that are kept elsewhere.
func (r *ResourceManager) NotifyChanged() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.signalLocked()
}

func (r *ResourceManager) hasCapacityLocked() bool {
	return !r.maintaining && r.activeJobs+r.reservedJobs < r.maxJobs
}

func (r *ResourceManager) signalLocked() {
	close(r.waitCh)
	r.waitCh = make(chan struct{})
}

func (r *ResourceManager) waitAndClaim(ctx context.Context, asReservation bool) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		r.mu.Lock()
		if r.hasCapacityLocked() {
			if asReservation {
				r.reservedJobs++
			} else {
				r.activeJobs++
			}
			r.signalLocked()
			r.mu.Unlock()
			return nil
		}
		ch := r.waitCh
		r.mu.Unlock()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ch:
		}
	}
}

func (r *ResourceManager) promoteReservation() {
	r.mu.Lock()
	if r.reservedJobs > 0 {
		r.reservedJobs--
	}
	r.activeJobs++
	r.mu.Unlock()
}

func (r *ResourceManager) releaseActive() {
	r.mu.Lock()
	if r.activeJobs > 0 {
		r.activeJobs--
	}
	r.signalLocked()
	r.mu.Unlock()

	// Broadcast slot availability without blocking
	select {
	case r.notifyCh <- struct{}{}:
	default:
	}
}

func (r *ResourceManager) releaseReservation() {
	r.mu.Lock()
	if r.reservedJobs > 0 {
		r.reservedJobs--
	}
	r.signalLocked()
	r.mu.Unlock()

	select {
	case r.notifyCh <- struct{}{}:
	default:
	}
}

// ActiveCount returns the current number of active permits.
func (r *ResourceManager) ActiveCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.activeJobs
}

// MaxConcurrentJobs returns the maximum allowed concurrent jobs.
func (r *ResourceManager) MaxConcurrentJobs() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.maxJobs
}

// SlotAvailable returns a channel notified whenever a permit is released.
func (r *ResourceManager) SlotAvailable() <-chan struct{} {
	return r.notifyCh
}

// Resize dynamically adjusts the maximum concurrent jobs and wakes waiting acquirers.
func (r *ResourceManager) Resize(newMax int) error {
	if newMax <= 0 {
		return fmt.Errorf("newMax must be >= 1, got %d", newMax)
	}
	r.mu.Lock()
	r.maxJobs = newMax
	r.signalLocked()
	r.mu.Unlock()

	select {
	case r.notifyCh <- struct{}{}:
	default:
	}
	return nil
}

// BeginMaintenance acquires an exclusive maintenance gate on ResourceManager.
// It returns ErrMaintenanceBusy if active or reserved jobs exist, or ErrMaintenanceActive
// if maintenance is already held. While held, Reserve and Acquire block
// until the returned release function is called.
func (r *ResourceManager) BeginMaintenance() (func(), error) {
	r.mu.Lock()
	if r.maintaining {
		r.mu.Unlock()
		return nil, ErrMaintenanceActive
	}
	if r.activeJobs > 0 || r.reservedJobs > 0 {
		r.mu.Unlock()
		return nil, ErrMaintenanceBusy
	}
	r.maintaining = true
	r.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			r.endMaintenance()
		})
	}, nil
}

// busy reports whether a job or a maintenance pass is under way.
func (r *ResourceManager) busy() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.maintaining || r.activeJobs > 0 || r.reservedJobs > 0
}

// InMaintenance reports whether the exclusive maintenance gate is currently held.
func (r *ResourceManager) InMaintenance() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.maintaining
}

func (r *ResourceManager) endMaintenance() {
	r.mu.Lock()
	r.maintaining = false
	r.signalLocked()
	r.mu.Unlock()

	select {
	case r.notifyCh <- struct{}{}:
	default:
	}
}
