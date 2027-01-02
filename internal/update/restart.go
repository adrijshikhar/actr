package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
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
		if backup == "" {
			return failure{"The daemon did not stop. Restart it by hand to use v" + version + ".", err}
		}
		old := "v" + trimV(m.cfg.Version)
		if putErr := os.Rename(backup, m.cfg.Executable); putErr != nil {
			m.kept = true
			return failure{"The daemon did not stop, and " + old + " could not be put back. v" + version +
				" is installed. " + old + " is kept as " + backupName + " beside it.", errors.Join(err, putErr)}
		}
		m.kept = false
		return failure{"The daemon did not stop. " + old + " is installed again.", err}
	}
	err := m.startDaemon(version)
	if err == nil {
		m.kept = false
		removeBackup(backup)
		return nil
	}
	var other otherProgram
	if errors.As(err, &other) {
		return m.keepService(version, backup, other)
	}
	return m.goBack(version, backup, err)
}

// otherProgram is the version of a daemon that answers but does not run the updated program.
type otherProgram string

func (v otherProgram) Error() string { return "the daemon reports version " + string(v) }

// keepService puts the old program back but leaves the daemon alone: it runs another file.
func (m *Manager) keepService(version, backup string, other otherProgram) error {
	starts := "the daemon service starts another actr program (v" + string(other) + ")"
	if backup == "" {
		return failure{"v" + version + " is installed, but " + starts + ". Run actr service install to use v" + version + ".", other}
	}
	old := "v" + trimV(m.cfg.Version)
	if err := os.Rename(backup, m.cfg.Executable); err != nil {
		m.kept = true
		return failure{"The daemon service starts another actr program, and " + old + " could not be put back. v" + version +
			" is installed. " + old + " is kept as " + backupName + " beside it.", errors.Join(other, err)}
	}
	m.kept = false
	return failure{"The daemon service starts another actr program (v" + string(other) + "), not the one that was updated. " +
		old + " is installed again and the daemon is running. Run actr service install, then update again.", other}
}

func (m *Manager) goBack(version, backup string, cause error) error {
	if backup == "" {
		return failure{"The new version did not start. Homebrew cannot go back: v" + version +
			" is installed and the daemon is not running.", cause}
	}
	old := "v" + trimV(m.cfg.Version)
	if err := m.stopDaemon(); err != nil {
		m.kept = true
		return failure{"The new version did not start, and its daemon did not stop. v" + version +
			" is still installed. " + old + " is kept as " + backupName + " beside it.", errors.Join(cause, err)}
	}
	if err := os.Rename(backup, m.cfg.Executable); err != nil {
		m.kept = true
		return failure{"The new version did not start, and " + old + " could not be put back. v" + version +
			" is installed. " + old + " is kept as " + backupName + " beside it.", errors.Join(cause, err)}
	}
	m.kept = false
	if err := m.startDaemon(""); err != nil {
		return failure{"The new version did not start. " + old + " is back, but the daemon did not start.", errors.Join(cause, err)}
	}
	return failure{"The new version did not start. " + old + " is running again.", cause}
}

func (m *Manager) stopDaemon() error {
	// Stopping a daemon that never started can fail although nothing runs.
	if err := m.cfg.Service.Stop(); err != nil && !errors.Is(err, service.ErrStopPending) && !m.daemonDown() {
		return fmt.Errorf("stop service: %w", err)
	}
	return m.waitService(m.stopTimeout, func(status string, snap *monitor.Snapshot) bool {
		return !serviceBusy(status) && snap == nil
	})
}

func (m *Manager) daemonDown() bool {
	status, err := m.cfg.Service.Status()
	_, snapErr := m.snapshot(context.Background())
	return err == nil && !serviceBusy(status) && snapErr != nil
}

// startDaemon wants the daemon to run version or newer; "" accepts any. Old daemons report none.
func (m *Manager) startDaemon(version string) error {
	if err := m.cfg.Service.Start(); err != nil {
		return fmt.Errorf("start service: %w", err)
	}
	var got string
	err := m.waitService(m.startTimeout, func(status string, snap *monitor.Snapshot) bool {
		if !serviceRuns(status) || snap == nil {
			return false
		}
		got = trimV(snap.Version)
		return true
	})
	if err == nil && version != "" && got != "" && got != version && !newer(got, version) {
		return otherProgram(got)
	}
	return err
}

func (m *Manager) waitService(limit time.Duration, done func(status string, snap *monitor.Snapshot) bool) error {
	deadline := time.Now().Add(limit)
	for {
		status, err := m.cfg.Service.Status()
		snap, snapErr := m.snapshot(context.Background())
		if snapErr != nil {
			snap = nil
		}
		if err == nil && done(status, snap) {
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
