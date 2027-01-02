package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/service"
)

func serviceRuns(status string) bool { return status == "running" || status == "active" }

// serviceBusy is true while the service has not reached a stopped state.
func serviceBusy(status string) bool {
	switch status {
	case "running", "active", "starting", "stopping", "activating", "deactivating", "reloading", "refreshing":
		return true
	}
	return false
}

// restart moves a daemon that the service runs to the new program. backup is empty with Homebrew.
func (m *Manager) restart(version, backup string) error {
	if m.cfg.Lock != nil {
		unlock := m.cfg.Lock()
		defer unlock()
	}
	status, statusErr := m.cfg.Service.Status()
	if statusErr != nil || !serviceRuns(status) {
		if statusErr != nil {
			logger.Warn("update: cannot tell whether the service runs", "error", statusErr)
		}
		m.noteByHand()
		removeBackup(backup)
		return nil
	}
	m.setState(stateRestarting)

	if err := m.stopDaemon(); err != nil {
		removeBackup(backup)
		return failure{"The daemon did not stop. Restart it by hand to use v" + version + ".", err}
	}
	err := m.startDaemon()
	if err == nil {
		removeBackup(backup)
		return nil
	}
	return m.goBack(version, backup, err)
}

func (m *Manager) goBack(version, backup string, cause error) error {
	if backup == "" {
		return failure{"The new version did not start. Homebrew cannot go back: v" + version +
			" is installed and the daemon is not running.", cause}
	}
	old := "v" + trimV(m.cfg.Version)
	if err := m.stopDaemon(); err != nil {
		logger.Warn("update: failed to stop the new daemon", "error", err)
	}
	if err := os.Rename(backup, m.cfg.Executable); err != nil {
		return failure{"The new version did not start, and " + old + " could not be put back.", errors.Join(cause, err)}
	}
	if err := m.startDaemon(); err != nil {
		return failure{"The new version did not start. " + old + " is back, but the daemon did not start.", errors.Join(cause, err)}
	}
	return failure{"The new version did not start. " + old + " is running again.", cause}
}

func (m *Manager) stopDaemon() error {
	if err := m.cfg.Service.Stop(); err != nil && !errors.Is(err, service.ErrStopPending) {
		return fmt.Errorf("stop service: %w", err)
	}
	return m.waitService(m.stopTimeout, func(status string, answers bool) bool {
		return !serviceBusy(status) && !answers
	})
}

func (m *Manager) startDaemon() error {
	if err := m.cfg.Service.Start(); err != nil {
		return fmt.Errorf("start service: %w", err)
	}
	return m.waitService(m.startTimeout, func(status string, answers bool) bool {
		return serviceRuns(status) && answers
	})
}

func (m *Manager) waitService(limit time.Duration, done func(status string, answers bool) bool) error {
	deadline := time.Now().Add(limit)
	for {
		status, err := m.cfg.Service.Status()
		_, snapErr := m.snapshot(context.Background())
		if err == nil && done(status, snapErr == nil) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("service still %q after %s", status, limit)
		}
		time.Sleep(min(m.poll, 500*time.Millisecond))
	}
}

// noteByHand records that a daemon which the service does not manage still runs the old program.
func (m *Manager) noteByHand() {
	if _, err := m.snapshot(context.Background()); unreachable(err) {
		return
	}
	now := time.Now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.set.ByHandSince = &now
	m.saveLocked()
}

func (m *Manager) setState(state string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = state
}

func removeBackup(backup string) {
	if backup != "" {
		removeQuiet(backup)
	}
}
