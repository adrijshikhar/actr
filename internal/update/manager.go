// Package update looks for a new actr release and installs it.
package update

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
)

const (
	stateIdle       = "idle"
	stateWaiting    = "waiting"
	stateInstalling = "installing"
	stateRestarting = "restarting"
	stateFailed     = "failed"

	daemonTimeout = 2 * time.Second
	checkTimeout  = 10 * time.Second
)

// Daemon is the part of the daemon socket that an update needs.
type Daemon interface {
	GetSnapshot(ctx context.Context) (*monitor.Snapshot, error)
	SetHold(ctx context.Context, d time.Duration) (active, polling int, err error)
	ReleaseHold(ctx context.Context) error
}

// Service controls the daemon's background service.
type Service struct {
	Status func() (string, error)
	Start  func() error
	Stop   func() error
}

// Config holds what the manager knows about this installation and every way it acts on it.
type Config struct {
	Version string // of this program; anything but three numbers blocks updates
	// Development marks a build that no release made, whatever its version says.
	Development bool
	ConfigDir   string
	Executable  string // resolved path of this program
	GOOS        string
	GOARCH      string
	Daemon      Daemon
	Service     Service
	Lock        func() (unlock func()) // the lock of the start and stop buttons
	Run         func(ctx context.Context, name string, args ...string) ([]byte, error)
	StopWeb     func()
}

// Manager implements web.UpdateManager.
type Manager struct {
	cfg  Config
	ctx  context.Context
	inst installation

	latestURL    string
	downloadBase string
	client       *http.Client
	poll         time.Duration
	renew        time.Duration
	startTimeout time.Duration
	stopTimeout  time.Duration

	mu      sync.Mutex
	set     settings
	state   string
	message string
	jobs    int
	version string // of the install that runs
	kept    bool   // the backup holds the program that worked; only the install goroutine uses it
	program string // what to start after a successful update
	cancel  context.CancelFunc
	done    chan struct{} // closed when the current install ends; nil before the first

	failedVersion string
	failedOn      string
	skipped       string // version whose waiting the user cancelled
	triedCheck    time.Time
	nightlyOn     string
}

// New returns a manager whose background work ends with ctx.
func New(ctx context.Context, cfg Config) *Manager {
	return &Manager{
		cfg:          cfg,
		ctx:          ctx,
		inst:         detect(cfg),
		latestURL:    latestURL,
		downloadBase: downloadBase,
		client:       &http.Client{Timeout: 5 * time.Minute},
		poll:         3 * time.Second,
		renew:        15 * time.Second,
		startTimeout: 30 * time.Second,
		stopTimeout:  2 * time.Minute,
		set:          loadSettings(filepath.Join(cfg.ConfigDir, settingsFile)),
		state:        stateIdle,
	}
}

// Status never waits longer than daemonTimeout.
func (m *Manager) Status(ctx context.Context) (web.UpdateStatus, error) {
	snap, reachErr := m.snapshot(ctx)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.clearByHandLocked(snap, reachErr)

	jobs := m.jobs
	if m.state != stateWaiting {
		jobs = 0
		if snap != nil {
			jobs = len(snap.ActiveJobs)
		}
	}
	current := trimV(m.cfg.Version)
	url := releasesURL
	if m.set.Latest != "" {
		url += "/tag/v" + m.set.Latest
	}
	return web.UpdateStatus{
		Current:       current,
		Latest:        m.set.Latest,
		Available:     m.inst.blocked != "development" && newer(m.set.Latest, current),
		CheckedAt:     m.set.CheckedAt,
		ReleaseURL:    url,
		State:         m.state,
		JobsRunning:   jobs,
		Error:         m.message,
		Blocked:       m.inst.blocked,
		Command:       m.inst.command,
		Policy:        m.set.Policy,
		RestartByHand: m.set.ByHandSince != nil,
	}, nil
}

func (m *Manager) snapshot(ctx context.Context) (*monitor.Snapshot, error) {
	if m.cfg.Daemon == nil {
		return nil, fs.ErrNotExist
	}
	ctx, cancel := context.WithTimeout(ctx, daemonTimeout)
	defer cancel()
	return m.cfg.Daemon.GetSnapshot(ctx)
}

// unreachable is true when nothing listens on the daemon socket.
func unreachable(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED)
}

// clearByHandLocked drops the "restart by hand" note once the daemon has been restarted or stopped.
func (m *Manager) clearByHandLocked(snap *monitor.Snapshot, reachErr error) {
	since := m.set.ByHandSince
	if since == nil {
		return
	}
	restarted := snap != nil && snap.UptimeSeconds > 0 && time.Now().Add(-time.Duration(snap.UptimeSeconds)*time.Second).After(since.Add(time.Second))
	if !restarted && !unreachable(reachErr) {
		return
	}
	m.set.ByHandSince = nil
	m.saveLocked()
}

func (m *Manager) saveLocked() {
	if err := m.set.save(filepath.Join(m.cfg.ConfigDir, settingsFile)); err != nil {
		logger.Error("update: failed to save settings", "error", err)
	}
}

// Check looks for a new version now.
func (m *Manager) Check(ctx context.Context) (web.UpdateStatus, error) {
	version, err := m.fetchLatest(ctx)
	if err != nil {
		return web.UpdateStatus{}, errors.Join(web.ErrUpdateCheck, err)
	}
	now := time.Now().UTC()
	m.mu.Lock()
	m.set.CheckedAt = &now
	if version != "" {
		m.set.Latest = version
	}
	m.saveLocked()
	m.mu.Unlock()
	return m.Status(ctx)
}

// SetPolicy stores when updates install by themselves.
func (m *Manager) SetPolicy(_ context.Context, policy web.UpdatePolicy) error {
	if !validPolicy(policy) {
		return web.ErrUpdatePolicy
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	next := m.set
	next.Policy = policy
	if err := next.save(filepath.Join(m.cfg.ConfigDir, settingsFile)); err != nil {
		return err
	}
	m.set = next
	return nil
}

// Result waits for a running install and returns the program to start, if an update succeeded.
func (m *Manager) Result() (string, bool) {
	m.wait()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.program, m.program != ""
}

func (m *Manager) wait() {
	m.mu.Lock()
	done := m.done
	m.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (m *Manager) busyLocked() bool {
	if m.program != "" {
		return true
	}
	if m.done == nil {
		return false
	}
	select {
	case <-m.done:
		return false
	default:
		return true
	}
}
