package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVersions(t *testing.T) {
	tests := []struct {
		latest, current string
		newer           bool
	}{
		{"0.6.0", "0.5.0", true}, {"0.10.0", "0.9.9", true}, {"1.0.0", "0.99.99", true},
		{"0.5.0", "0.5.0", false}, {"0.4.0", "0.5.0", false},
		{"0.6", "0.5.0", false}, {"0.6.0-rc1", "0.5.0", false}, {"0.6.0", "dev", false}, {"", "0.5.0", false},
		{"0.6.0/../..", "0.5.0", false}, {"0.+6.0", "0.5.0", false},
	}
	for _, tt := range tests {
		assert.Equal(t, tt.newer, newer(tt.latest, tt.current), "%q after %q", tt.latest, tt.current)
	}
}

func TestInstallKinds(t *testing.T) {
	tests := []struct {
		exe, goos, version string
		blocked, command   string
	}{
		{"/opt/homebrew/Caskroom/actr/0.5.0/actr", "darwin", "0.5.0", "", "brew upgrade --cask actr"},
		{"/usr/local/Cellar/actr/0.5.0/bin/actr", "darwin", "0.5.0", "", "brew upgrade actr"},
		{"/nowhere/actr", "linux", "0.5.0", "not_writable", curlCommand},
		{"/nowhere/actr", "windows", "0.5.0", "unsupported", ""},
		{"/system/bin/linker64", "android", "0.5.0", "unsupported", ""},
		{"/nowhere/actr", "linux", "dev", "development", curlCommand},
		{"/nowhere/actr", "linux", "0.5.1-snapshot", "development", curlCommand},
	}
	for _, tt := range tests {
		m := New(context.Background(), Config{Executable: tt.exe, GOOS: tt.goos, Version: tt.version, ConfigDir: t.TempDir()})
		st := status(t, m)
		assert.Equal(t, tt.blocked, st.Blocked, tt.exe+" "+tt.version)
		assert.Equal(t, tt.command, st.Command, tt.exe)
	}
}

func TestCheckIgnoresOtherTagsAndSurvivesBrokenSettings(t *testing.T) {
	w := newWorld(t)
	var dir string
	m := w.manager(func(c *Config) {
		dir = c.ConfigDir
		require.NoError(t, os.WriteFile(filepath.Join(dir, "update.json"), []byte("{broken"), 0o600))
	})
	assert.Equal(t, web.UpdateAsk, status(t, m).Policy)

	w.tag = "nightly"
	st, err := m.Check(context.Background())
	require.NoError(t, err)
	assert.False(t, st.Available)
	assert.Empty(t, st.Latest)

	w.tag = "v0.6.0"
	st, err = m.Check(context.Background())
	require.NoError(t, err)
	assert.True(t, st.Available)
	assert.Equal(t, "0.6.0", st.Latest)
	assert.NotNil(t, st.CheckedAt)

	require.NoError(t, m.SetPolicy(context.Background(), web.UpdateNightly))
	require.ErrorIs(t, m.SetPolicy(context.Background(), "weekly"), web.ErrUpdatePolicy)
	again := New(context.Background(), Config{ConfigDir: dir, Version: "0.5.0", Executable: w.exe})
	st = status(t, again)
	assert.Equal(t, web.UpdateNightly, st.Policy)
	assert.Equal(t, "0.6.0", st.Latest)
	info, err := os.Stat(filepath.Join(dir, "update.json"))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	m.latestURL += "-gone"
	_, err = m.Check(context.Background())
	assert.ErrorIs(t, err, web.ErrUpdateCheck)
}

func TestInstallNowReplacesThenRestarts(t *testing.T) {
	w := newWorld(t)
	m := w.manager()
	st := install(t, m, false)
	assert.Equal(t, "restarting", st.State, st.Error)
	assert.Equal(t, "0.6.0", content(t, w.exe))
	assert.Equal(t, "lock stop start:0.6.0 unlock stopweb", w.events())
	path, ok := m.Result()
	assert.True(t, ok)
	assert.Equal(t, w.exe, path)
	left, err := os.ReadDir(filepath.Dir(w.exe))
	require.NoError(t, err)
	assert.Len(t, left, 1, "no temporary or old file stays")
}

func TestBadDownloadLeavesTheProgramAlone(t *testing.T) {
	good := newWorld(t).archive
	tests := []struct {
		name string
		prep func(w *world)
	}{
		{"wrong checksum", func(w *world) { w.sums = strings64("0") + "  actr_0.6.0_linux_amd64.tar.gz\n" }},
		{"no checksum line", func(w *world) { w.sums = strings64("0") + "  other.tar.gz\n" }},
		{"two checksum lines", func(w *world) { w.sums = twice(sumLine(w.archive)) }},
		{"cut archive", func(w *world) { w.archive = good[:len(good)/2] }},
		{"no program inside", func(w *world) { w.archive = tarGz(w.t, map[string]string{"bin/actr": "0.6.0"}) }},
		{"wrong version inside", func(w *world) { w.archive = tarGz(w.t, map[string]string{"actr": "0.4.0"}) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := newWorld(t)
			tt.prep(w)
			m := w.manager()
			st := install(t, m, false)
			assert.Equal(t, "failed", st.State)
			assert.NotEmpty(t, st.Error)
			assert.NotContains(t, st.Error, w.exe, "no paths in messages")
			assert.Equal(t, "0.5.0", content(t, w.exe))
			assert.Empty(t, w.events(), "no job is interrupted")
			_, ok := m.Result()
			assert.False(t, ok)
			left, err := os.ReadDir(filepath.Dir(w.exe))
			require.NoError(t, err)
			assert.Len(t, left, 1)
		})
	}
}

func TestNewDaemonDoesNotStartSoOldOneReturns(t *testing.T) {
	w := newWorld(t)
	w.startWorks = func(program string) bool { return program == "0.5.0" }
	m := w.manager()
	st := install(t, m, false)
	assert.Equal(t, "failed", st.State)
	assert.Equal(t, "The new version did not start. v0.5.0 is running again.", st.Error)
	assert.Equal(t, "0.5.0", content(t, w.exe))
	assert.Equal(t, "lock stop start:0.6.0 stop start:0.5.0 unlock", w.events())
	_, ok := m.Result()
	assert.False(t, ok)
}

func TestDaemonOutsideTheServiceIsNotTouched(t *testing.T) {
	w := newWorld(t)
	w.running = false
	m := w.manager()
	st := install(t, m, false)
	assert.True(t, st.RestartByHand)
	assert.Equal(t, "lock unlock stopweb", w.events())
}

func TestHomebrew(t *testing.T) {
	setup := func(t *testing.T, gives string) (*world, *Manager) {
		w := newWorld(t)
		prefix := t.TempDir()
		w.exe = filepath.Join(prefix, "bin", "actr")
		versioned := filepath.Join(prefix, "Caskroom", "actr", "0.5.0", "actr")
		require.NoError(t, os.MkdirAll(filepath.Dir(w.exe), 0o755))
		require.NoError(t, os.WriteFile(w.exe, []byte("0.5.0"), 0o755))
		w.brewGives = gives
		return w, w.manager(func(c *Config) { c.Executable, c.GOOS = versioned, "darwin" })
	}
	t.Run("upgrades and starts the linked program", func(t *testing.T) {
		w, m := setup(t, "0.6.0")
		st := install(t, m, false)
		assert.Equal(t, "restarting", st.State, st.Error)
		assert.Equal(t, "brew:update brew:upgrade,--cask,adrijshikhar/tap/actr lock stop start:0.6.0 unlock stopweb", w.events())
		path, _ := m.Result()
		assert.Equal(t, w.exe, path)
		assert.Zero(t, w.downloads)
	})
	t.Run("behind the release", func(t *testing.T) {
		w, m := setup(t, "0.5.0")
		st := install(t, m, false)
		assert.Equal(t, "Homebrew does not have v0.6.0 yet. Try again later.", st.Error)
		assert.NotContains(t, w.events(), "stop")
	})
	t.Run("the service starts the old version", func(t *testing.T) {
		w, m := setup(t, "0.6.0")
		w.version = "0.5.0"
		st := install(t, m, false)
		assert.Equal(t, "failed", st.State)
		assert.Equal(t, "v0.6.0 is installed, but the daemon service starts another actr program (v0.5.0). "+
			"Run actr service install to use v0.6.0.", st.Error)
	})
	t.Run("cannot go back", func(t *testing.T) {
		w, m := setup(t, "0.6.0")
		w.startWorks = func(string) bool { return false }
		st := install(t, m, false)
		assert.Equal(t, "The new version did not start. Homebrew cannot go back: v0.6.0 is installed and the daemon is not running.", st.Error)
	})
}

func TestWhenIdleWaitsAndKeepsTheHold(t *testing.T) {
	w := newWorld(t)
	w.active = []int{2, 1, 0}
	m := w.manager()
	st := install(t, m, true)
	assert.Equal(t, "restarting", st.State, st.Error)
	assert.Regexp(t, `^hold hold hold .*lock stop (hold )*start:0.6.0 .*release`, w.events())
}

func TestWhenIdleWithOldOrStoppedDaemon(t *testing.T) {
	old := newWorld(t)
	old.holdErr = monitor.ErrHoldUnsupported
	assert.Equal(t, "restarting", install(t, old.manager(), true).State)
	assert.NotContains(t, old.events(), "release")

	off := newWorld(t)
	off.running, off.socket = false, false
	st := install(t, off.manager(), true)
	assert.Equal(t, "restarting", st.State, st.Error)
	assert.False(t, st.RestartByHand)
}

func TestCancelGivesTheHoldBack(t *testing.T) {
	w := newWorld(t)
	w.active, w.jobs = []int{3}, 3
	m := w.manager()
	ctx := context.Background()
	require.ErrorIs(t, m.Cancel(ctx), web.ErrUpdateNoCancel)
	require.ErrorIs(t, m.Install(ctx, true), web.ErrUpdateNone)
	_, err := m.Check(ctx)
	require.NoError(t, err)
	require.NoError(t, m.Install(ctx, true))
	require.ErrorIs(t, m.Install(ctx, false), web.ErrUpdateBusy)
	require.Eventually(t, func() bool { return status(t, m).JobsRunning == 3 }, time.Second, time.Millisecond)
	assert.Equal(t, "waiting", status(t, m).State)

	require.NoError(t, m.Cancel(ctx))
	assert.Equal(t, "idle", status(t, m).State)
	assert.Regexp(t, `release$`, w.events())
	assert.Zero(t, w.downloads)
}

func TestSchedule(t *testing.T) {
	noon := time.Date(2027, 1, 2, 12, 0, 0, 0, time.Local)
	t.Run("ask only checks", func(t *testing.T) {
		w := newWorld(t)
		m := w.manager()
		m.tick(noon)
		m.wait()
		assert.True(t, status(t, m).Available)
		assert.Zero(t, w.downloads)
	})
	t.Run("idle installs, a failed version not again that day", func(t *testing.T) {
		w := newWorld(t)
		w.sums = strings64("0") + "  other\n"
		var failures int
		m := w.manager()
		require.NoError(t, m.SetPolicy(context.Background(), web.UpdateIdle))
		start := time.Now()
		attempt := func(at time.Time) {
			m.tick(at)
			m.wait()
			if status(t, m).State == "failed" {
				failures++
				m.mu.Lock()
				m.state = stateIdle // so that the next attempt is visible
				m.mu.Unlock()
			}
		}
		attempt(start)
		attempt(start)
		assert.Equal(t, 1, failures)
		attempt(start.AddDate(0, 0, 1))
		assert.Equal(t, 2, failures)
	})
	t.Run("nightly waits for 03:00", func(t *testing.T) {
		w := newWorld(t)
		m := w.manager()
		require.NoError(t, m.SetPolicy(context.Background(), web.UpdateNightly))
		m.tick(noon)
		m.wait()
		assert.Zero(t, w.downloads)
		m.tick(noon.Add(15 * time.Hour))
		m.wait()
		assert.Equal(t, 1, w.downloads)
	})
}

func TestRealClientSeesAStoppedDaemon(t *testing.T) {
	dir, err := os.MkdirTemp("", "u") // socket paths have a short limit
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	_, err = monitor.NewClient(filepath.Join(dir, "gone.sock")).GetSnapshot(context.Background())
	require.Error(t, err)
	assert.True(t, unreachable(err), err.Error())
}

func TestDaemonWithoutUptimeKeepsTheByHandNote(t *testing.T) {
	w := newWorld(t)
	w.noUptime = true
	m := w.manager()
	since := time.Now().Add(-time.Minute)
	m.set.ByHandSince = &since
	assert.True(t, status(t, m).RestartByHand)
}

func TestDaemonDoesNotStopSoOldProgramReturns(t *testing.T) {
	w := newWorld(t)
	w.stopErr = errors.New("busy")
	m := w.manager()
	st := install(t, m, false)
	assert.Equal(t, "failed", st.State)
	assert.Equal(t, "The daemon did not stop. v0.5.0 is installed again.", st.Error)
	assert.Equal(t, "0.5.0", content(t, w.exe))
	left, err := os.ReadDir(filepath.Dir(w.exe))
	require.NoError(t, err)
	assert.Len(t, left, 1)
}

func TestNewDaemonDoesNotStopSoOldProgramIsKept(t *testing.T) {
	w := newWorld(t)
	stuck := true
	m := w.manager(func(c *Config) {
		start, stop := c.Service.Start, c.Service.Stop
		// The new daemon runs but never answers.
		c.Service.Start = func() error {
			err := start()
			if content(t, w.exe) == "0.6.0" {
				w.mu.Lock()
				w.running, w.socket = true, false
				w.mu.Unlock()
			}
			return err
		}
		c.Service.Stop = func() error {
			w.mu.Lock()
			running, answers := w.running, w.socket
			w.mu.Unlock()
			if stuck && running && !answers {
				return errors.New("busy")
			}
			return stop()
		}
	})
	st := install(t, m, false)
	assert.Equal(t, "The new version did not start, and its daemon did not stop. "+
		"v0.6.0 is still installed. v0.5.0 is kept as .actr.old beside it.", st.Error)
	assert.Equal(t, "0.6.0", content(t, w.exe))
	backup := filepath.Join(filepath.Dir(w.exe), backupName)
	assert.Equal(t, "0.5.0", content(t, backup))

	// "Try again" must not copy the new program over the kept one.
	stuck = false
	st = install(t, m, false)
	assert.Equal(t, "The new version did not start. v0.5.0 is running again.", st.Error)
	assert.Equal(t, "0.5.0", content(t, w.exe))
}

func TestUnknownServiceStatusIsNotIdle(t *testing.T) {
	w := newWorld(t)
	w.socket = false
	m := w.manager(func(c *Config) {
		c.Service.Status = func() (string, error) { return "", errors.New("no answer") }
	})
	idle, _ := m.askIdle(context.Background())
	assert.False(t, idle)
}

func TestCancelSkipsTheVersionThatWaited(t *testing.T) {
	w := newWorld(t)
	w.active = []int{3}
	m := w.manager()
	ctx := context.Background()
	_, err := m.Check(ctx)
	require.NoError(t, err)
	require.NoError(t, m.Install(ctx, true))
	w.mu.Lock()
	w.tag = "v0.7.0"
	w.mu.Unlock()
	_, err = m.Check(ctx)
	require.NoError(t, err)
	require.NoError(t, m.Cancel(ctx))
	assert.Equal(t, "0.6.0", m.skipped)
}

func TestRestartedDaemonReportsTheNewVersion(t *testing.T) {
	w := newWorld(t)
	w.version = "v0.6.0"
	st := install(t, w.manager(), false)
	assert.Equal(t, "restarting", st.State, st.Error)
}

// A service installed with another program file can never report the new version.
func TestServiceStartsAnotherProgramSoOldOneReturns(t *testing.T) {
	w := newWorld(t)
	w.version = "v0.4.0"
	m := w.manager()
	st := install(t, m, false)
	assert.Equal(t, "failed", st.State)
	assert.Equal(t, "The daemon service starts another actr program (v0.4.0), not the one that was updated. "+
		"v0.5.0 is installed again and the daemon is running. Run actr service install, then update again.", st.Error)
	assert.Equal(t, "0.5.0", content(t, w.exe))
	assert.Equal(t, "lock stop start:0.6.0 unlock", w.events(), "the running daemon is not interrupted again")
	left, err := os.ReadDir(filepath.Dir(w.exe))
	require.NoError(t, err)
	assert.Len(t, left, 1)
}
