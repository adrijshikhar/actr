package update

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/web"
)

// failure carries the sentence that the page shows; the cause only reaches the log.
type failure struct {
	message string
	cause   error
}

func (f failure) Error() string { return fmt.Sprintf("%s: %v", f.message, f.cause) }

func (f failure) Unwrap() error { return f.cause }

// Install starts the update in the background.
func (m *Manager) Install(_ context.Context, whenIdle bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.startLocked(whenIdle)
}

func (m *Manager) startLocked(whenIdle bool) error {
	switch {
	case m.inst.blocked != "":
		return web.ErrUpdateBlocked
	case m.busyLocked():
		return web.ErrUpdateBusy
	case !newer(m.set.Latest, trimV(m.cfg.Version)):
		return web.ErrUpdateNone
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel, m.done = cancel, make(chan struct{})
	m.message, m.jobs = "", 0
	m.version = m.set.Latest
	m.state = stateInstalling
	if whenIdle {
		m.state = stateWaiting
	}
	go m.run(ctx, cancel, m.set.Latest, whenIdle, m.done)
	return nil
}

// Cancel stops an update that still waits for jobs and returns after the daemon takes jobs again.
func (m *Manager) Cancel(context.Context) error {
	m.mu.Lock()
	if m.state != stateWaiting {
		m.mu.Unlock()
		return web.ErrUpdateNoCancel
	}
	m.cancel()
	m.skipped = m.version
	done := m.done
	m.mu.Unlock()
	<-done
	return nil
}

func (m *Manager) run(ctx context.Context, cancel context.CancelFunc, version string, whenIdle bool, done chan struct{}) {
	defer close(done)
	defer cancel()

	err := m.install(ctx, version, whenIdle)

	m.mu.Lock()
	switch {
	case err == nil:
		m.state, m.program = stateRestarting, m.inst.program
	case ctx.Err() != nil && errors.Is(err, context.Canceled):
		m.state = stateIdle
	default:
		var f failure
		if !errors.As(err, &f) {
			f = failure{"The update failed. See the log of the dashboard.", err}
		}
		logger.Error("update: install failed", "version", version, "error", err)
		m.state, m.message = stateFailed, f.message
		m.failedVersion, m.failedOn = version, today(time.Now())
	}
	m.mu.Unlock()

	if err == nil && m.cfg.StopWeb != nil {
		m.cfg.StopWeb()
	}
}

func (m *Manager) install(ctx context.Context, version string, whenIdle bool) error {
	if whenIdle {
		release, err := m.waitIdle(ctx)
		if err != nil {
			return err
		}
		defer release()
		if !m.leaveWaiting(ctx) {
			return context.Canceled
		}
	}
	if m.inst.brew != "" {
		if err := m.upgradeWithBrew(ctx, version); err != nil {
			return err
		}
		return m.restart(version, "")
	}
	backup, err := m.replaceFile(ctx, version)
	if err != nil {
		return err
	}
	return m.restart(version, backup)
}

// leaveWaiting ends the time in which Cancel is possible.
func (m *Manager) leaveWaiting(ctx context.Context) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	m.state = stateInstalling
	return true
}

func (m *Manager) replaceFile(ctx context.Context, version string) (string, error) {
	program, err := m.download(ctx, version)
	if err != nil {
		return "", failure{"The download failed or was damaged. Nothing was changed.", err}
	}
	defer removeQuiet(program) // gone already after the rename

	got, err := m.versionOf(ctx, program)
	if err == nil && got != version {
		err = fmt.Errorf("program reports version %q", got)
	}
	if err != nil {
		return "", failure{"The new program does not run as v" + version + ". Nothing was changed.", err}
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	backup, err := replace(program, m.cfg.Executable, m.kept)
	if err != nil {
		return "", failure{"The new program could not be put in place. Nothing was changed.", err}
	}
	return backup, nil
}

// upgradeWithBrew is not stopped by the dashboard's shutdown: a killed brew can leave a broken install.
func (m *Manager) upgradeWithBrew(ctx context.Context, version string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), brewTimeout)
	defer cancel()
	upgrade := []string{"upgrade", "adrijshikhar/tap/actr"}
	if m.inst.cask {
		upgrade = []string{"upgrade", "--cask", "adrijshikhar/tap/actr"}
	}
	for _, args := range [][]string{{"update"}, upgrade} {
		if out, err := m.cfg.Run(ctx, m.inst.brew, args...); err != nil {
			logger.Error("update: brew failed", "step", args[0], "output", string(out))
			return failure{"Homebrew could not update actr. Run " + m.inst.command + " to see why.", err}
		}
	}
	got, err := m.versionOf(ctx, m.inst.program)
	if err != nil {
		return failure{"The program from Homebrew does not run.", err}
	}
	if got != version && !newer(got, version) {
		return failure{"Homebrew does not have v" + version + " yet. Try again later.", fmt.Errorf("has %q", got)}
	}
	return nil
}

func removeQuiet(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		logger.Warn("update: failed to remove a temporary file", "error", err)
	}
}
