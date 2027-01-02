//go:build !windows

package storage

import (
	"context"
	"errors"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	longID = "3f2a9c1e-0000-4444-8888-123456789012"
	doneID = "7c7c7c7c-0000-4444-8888-123456789012"
)

// done is the folder of a finished job; newEnv makes the _temp folder that proves it.
var done = engine.JobDirName("done", doneID)

type env struct {
	home, config, work, log, outside string
	jobs                             []*monitor.JobInfo
	snapshotErr                      error
	locked                           bool
	onSnapshot                       func()
}

func newEnv(t *testing.T) *env {
	t.Helper()
	base := t.TempDir()
	e := &env{
		home: filepath.Join(base, "home"), config: filepath.Join(base, "home", ".actr"),
		outside: filepath.Join(base, "outside"),
	}
	e.work, e.log = filepath.Join(e.config, "_work"), filepath.Join(e.config, "daemon.log")
	write(t, filepath.Join(e.outside, "precious"), "keep me")
	require.NoError(t, os.MkdirAll(filepath.Join(e.work, "_temp", doneID), 0o755))
	write(t, e.log, "line\n")
	return e
}

func write(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o644))
}

func (e *env) manager() *Manager {
	return New(Options{
		ConfigDir: e.config, LogPath: e.log, HomeDir: e.home,
		Snapshot: func(context.Context) (*monitor.Snapshot, error) {
			if e.onSnapshot != nil {
				e.onSnapshot()
			}
			if e.snapshotErr != nil {
				return nil, e.snapshotErr
			}
			return &monitor.Snapshot{ActiveJobs: e.jobs}, nil
		},
		DaemonLocked: func() (bool, error) { return e.locked, nil },
	})
}

func cleanAll(t *testing.T, m *Manager, items ...web.StorageItemID) web.StorageCleanUp {
	t.Helper()
	require.NoError(t, m.CleanUp(t.Context(), items))
	m.Wait()
	status, err := m.Status(t.Context())
	require.NoError(t, err)
	require.NotNil(t, status.CleanUp)
	return *status.CleanUp
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func TestCleanUpKeepsEverythingElse(t *testing.T) {
	e := newEnv(t)
	link := engine.JobDirName("link", doneID)
	gone := []string{done, "_temp/" + doneID, "_temp/loose.txt"}
	kept := []string{"build-abc", "backup-20240101", "my-project", "-0a1b2c3d", "notes-0a1b2c3d.txt", "x-0A1B2C3Dz/f", "_actions/a", "_tool/t"}
	write(t, filepath.Join(e.work, done, "f"), "x")
	write(t, filepath.Join(e.work, "_temp", doneID, "f"), "x")
	write(t, filepath.Join(e.work, "backup-20240101/f"), "x")
	write(t, filepath.Join(e.work, "_temp/loose.txt"), "x")
	write(t, filepath.Join(e.work, "build-abc/f"), "x")
	write(t, filepath.Join(e.work, "my-project/f"), "x")
	write(t, filepath.Join(e.work, "-0a1b2c3d/f"), "x")
	for _, name := range []string{"notes-0a1b2c3d.txt", "x-0A1B2C3Dz/f", "_actions/a", "_tool/t"} {
		write(t, filepath.Join(e.work, name), "x")
	}
	require.NoError(t, os.Symlink(e.outside, filepath.Join(e.work, link)))
	require.NoError(t, os.Symlink(e.outside, filepath.Join(e.work, done, "inner")))
	require.NoError(t, os.Symlink(e.outside, filepath.Join(e.work, "_temp/link")))

	result := cleanAll(t, e.manager(), web.StorageJobFolders)

	assert.Equal(t, "done", result.State)
	assert.Zero(t, result.Failed)
	assert.Positive(t, result.FreedBytes)
	for _, name := range append(gone, "_temp/link") {
		assert.False(t, exists(filepath.Join(e.work, name)), name)
	}
	for _, name := range append(kept, link) {
		assert.True(t, exists(filepath.Join(e.work, name)), name)
	}
	assert.FileExists(t, filepath.Join(e.outside, "precious"))
}

func TestCleanUpKeepsRunningJobs(t *testing.T) {
	e := newEnv(t)
	// Named, long id, unnamed (folder "workspace-…") and a name the snapshot does not have.
	folders := []string{
		engine.JobDirName("build (linux)", longID), engine.JobDirName("", "short"),
		engine.JobDirName("workspace", "9a9a9a9a-0000-4444-8888-123456789012"),
		engine.JobDirName("real name", "5b5b5b5b-0000-4444-8888-123456789012"),
		"_temp/" + longID, "_temp/short",
	}
	e.jobs = []*monitor.JobInfo{
		{ID: longID, Name: "build (linux)"}, {ID: "short", Name: "short"},
		{ID: "9a9a9a9a-0000-4444-8888-123456789012", Name: "9a9a9a9a-0000-4444-8888-123456789012"},
		{ID: "5b5b5b5b-0000-4444-8888-123456789012", Name: "other"},
	}
	for _, name := range folders {
		write(t, filepath.Join(e.work, name, "f"), "data")
	}
	write(t, filepath.Join(e.work, done, "f"), "data")
	m := e.manager()

	_, err := m.Status(t.Context())
	require.NoError(t, err)
	m.Wait()
	status, err := m.Status(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "ready", status.State)
	assert.Equal(t, 4, status.JobsRunning)
	assert.Less(t, status.Items[0].Bytes, status.TotalBytes-status.Items[4].Bytes)
	assert.Equal(t, []string{"", "jobs_running", "jobs_running", "jobs_running", ""}, []string{
		status.Items[0].Blocked, status.Items[1].Blocked, status.Items[2].Blocked, status.Items[3].Blocked, status.Items[4].Blocked,
	})
	assert.ErrorIs(t, m.CleanUp(t.Context(), []web.StorageItemID{web.StorageTools}), web.ErrStorageJobsRunning)

	cleanAll(t, m, web.StorageJobFolders)
	for _, name := range folders {
		assert.True(t, exists(filepath.Join(e.work, name, "f")), name)
	}
	assert.False(t, exists(filepath.Join(e.work, done)))
}

func TestCleanUpDeletesOnlyWhatWasListedBeforeAsking(t *testing.T) {
	e := newEnv(t)
	late := engine.JobDirName("new", longID)
	write(t, filepath.Join(e.work, done, "f"), "x")
	m := e.manager()
	calls := 0
	e.onSnapshot = func() {
		calls++
		if calls == 2 { // the question asked while cleaning, after the listing
			write(t, filepath.Join(e.work, late, "f"), "x")
			write(t, filepath.Join(e.work, "_temp", longID, "f"), "x")
		}
	}
	cleanAll(t, m, web.StorageJobFolders)
	assert.False(t, exists(filepath.Join(e.work, done)))
	assert.True(t, exists(filepath.Join(e.work, late, "f")))
}

func TestSharedFoldersStayWhenAJobStartsDuringCleanUp(t *testing.T) {
	e := newEnv(t)
	write(t, filepath.Join(e.work, "_tool/node"), "x")
	calls := 0
	e.onSnapshot = func() {
		calls++
		if calls == 2 {
			e.jobs = []*monitor.JobInfo{{ID: "late"}}
		}
	}
	result := cleanAll(t, e.manager(), web.StorageTools)
	assert.Equal(t, "failed", result.State)
	assert.FileExists(t, filepath.Join(e.work, "_tool/node"))
}

func TestCleanUpSharedFoldersAndLeftovers(t *testing.T) {
	e := newEnv(t)
	for _, name := range []string{"_actions/o/r/f", "_actions_meta/m", "._actions.delete-ab12/f", "_tool/node", "._tool.delete-cd/f"} {
		write(t, filepath.Join(e.work, name), "x")
	}
	// Go's module cache holds read-only folders.
	write(t, filepath.Join(e.work, "_tool/mod/pkg/f.go"), "x")
	require.NoError(t, os.Chmod(filepath.Join(e.work, "_tool/mod/pkg"), 0o555))
	require.NoError(t, os.Chmod(filepath.Join(e.work, "_tool/mod"), 0o555))
	require.NoError(t, os.Symlink(e.outside, filepath.Join(e.work, "_actions/o/link")))

	result := cleanAll(t, e.manager(), web.StorageActions, web.StorageTools)

	assert.Equal(t, "done", result.State)
	assert.Zero(t, result.Failed)
	left, err := os.ReadDir(e.work)
	require.NoError(t, err)
	require.Len(t, left, 1)
	assert.Equal(t, "_temp", left[0].Name())
	assert.FileExists(t, filepath.Join(e.outside, "precious"))
}

func TestLinkedToolCacheIsNotFollowed(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, os.Symlink(e.outside, filepath.Join(e.work, "_tool")))
	cleanAll(t, e.manager(), web.StorageTools)
	assert.FileExists(t, filepath.Join(e.outside, "precious"))
}

func TestDaemonLogIsEmptiedNotRemoved(t *testing.T) {
	e := newEnv(t)
	e.snapshotErr = errors.New("timeout")
	result := cleanAll(t, e.manager(), web.StorageDaemonLog)
	assert.Positive(t, result.FreedBytes)
	info, err := os.Stat(e.log)
	require.NoError(t, err)
	assert.Zero(t, info.Size())
}

func TestDaemonState(t *testing.T) {
	for _, tc := range []struct {
		name    string
		err     error
		locked  bool
		unknown bool
	}{
		{"socket missing", fs.ErrNotExist, false, false},
		{"refused", &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}, false, false},
		{"missing but locked", fs.ErrNotExist, true, true},
		{"refused but locked", syscall.ECONNREFUSED, true, true},
		{"timeout", context.DeadlineExceeded, false, true},
		{"bad status", errors.New("unexpected status 500"), false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.snapshotErr, e.locked = tc.err, tc.locked
			write(t, filepath.Join(e.work, done, "f"), "x")
			m := e.manager()
			err := m.CleanUp(t.Context(), []web.StorageItemID{web.StorageJobFolders})
			m.Wait()
			if !tc.unknown {
				require.NoError(t, err)
				assert.False(t, exists(filepath.Join(e.work, done)))
				return
			}
			assert.ErrorIs(t, err, web.ErrStorageDaemonUnknown)
			assert.True(t, exists(filepath.Join(e.work, done)))
			status, err := m.Status(t.Context())
			require.NoError(t, err)
			m.Wait()
			assert.Equal(t, "daemon_unknown", status.Items[0].Blocked)
			assert.Empty(t, status.Items[4].Blocked)
		})
	}
}

func TestRealClientErrorMeansStopped(t *testing.T) {
	dir, err := os.MkdirTemp("", "s") // socket paths have a short limit
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, os.RemoveAll(dir)) })
	refused := filepath.Join(dir, "r.sock")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: refused, Net: "unix"})
	require.NoError(t, err)
	listener.SetUnlinkOnClose(false)
	require.NoError(t, listener.Close())

	for _, socket := range []string{refused, filepath.Join(dir, "missing.sock")} {
		m := New(Options{
			Snapshot:     monitor.NewClient(socket).GetSnapshot,
			DaemonLocked: func() (bool, error) { return false, nil },
		})
		jobs, err := m.runningJobs(t.Context())
		assert.NoError(t, err, socket)
		assert.Empty(t, jobs)
	}
}

func TestCleanUpRefusals(t *testing.T) {
	m := newEnv(t).manager()
	assert.ErrorIs(t, m.CleanUp(t.Context(), nil), web.ErrStorageItem)
	assert.ErrorIs(t, m.CleanUp(t.Context(), []web.StorageItemID{"everything"}), web.ErrStorageItem)
	m.cleaning = true
	assert.ErrorIs(t, m.CleanUp(t.Context(), []web.StorageItemID{web.StorageDaemonLog}), web.ErrStorageBusy)
}

func TestHardLinkCountsOnce(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a/f"), string(make([]byte, 64<<10)))
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "b"), 0o755))
	require.NoError(t, os.Link(filepath.Join(dir, "a/f"), filepath.Join(dir, "b/f")))
	sizes := newSizer()
	first, second := sizes.size(filepath.Join(dir, "a")), sizes.size(filepath.Join(dir, "b"))
	assert.GreaterOrEqual(t, first, int64(64<<10))
	assert.Less(t, second, int64(64<<10))
	require.NoError(t, os.RemoveAll(filepath.Join(dir, "a")))
	assert.Less(t, sizes.size(filepath.Join(dir, "b")), int64(64<<10), "the other name was counted before")
}

// The scan after a clean-up can take a minute; until then the page must not show what is gone.
func TestSizesDropAtOnceAfterCleanUp(t *testing.T) {
	e := newEnv(t)
	write(t, filepath.Join(e.work, done, "f"), "data")
	write(t, filepath.Join(e.work, "_tool/node"), "data")
	m := e.manager()
	_, err := m.Status(t.Context())
	require.NoError(t, err)
	m.Wait()
	before := slices.Clone(m.targets)

	cleanAll(t, m, web.StorageJobFolders, web.StorageDaemonLog)
	left := stillThere(before)

	require.Len(t, left, 2)
	assert.Equal(t, web.StorageTools, left[0].item)
	assert.Positive(t, left[0].bytes)
	assert.Equal(t, web.StorageDaemonLog, left[1].item)
	assert.Zero(t, left[1].bytes)
}

func TestOldDaemonLogBelongsToTheDaemonLog(t *testing.T) {
	e := newEnv(t)
	write(t, e.log+".1", string(make([]byte, 64<<10)))
	m := e.manager()
	_, err := m.Status(t.Context())
	require.NoError(t, err)
	m.Wait()
	status, err := m.Status(t.Context())
	require.NoError(t, err)
	assert.GreaterOrEqual(t, status.Items[4].Bytes, int64(64<<10))

	result := cleanAll(t, m, web.StorageDaemonLog)
	assert.GreaterOrEqual(t, result.FreedBytes, int64(64<<10))
	assert.False(t, exists(e.log+".1"))
	assert.FileExists(t, e.log)

	// Also without a daemon.log.
	write(t, e.log+".1", "old")
	require.NoError(t, os.Remove(e.log))
	cleanAll(t, m, web.StorageDaemonLog)
	assert.False(t, exists(e.log+".1"))
}

func TestOldDaemonLogThatIsNoFileStays(t *testing.T) {
	e := newEnv(t)
	require.NoError(t, os.Symlink(filepath.Join(e.outside, "precious"), e.log+".1"))
	result := cleanAll(t, e.manager(), web.StorageDaemonLog)
	assert.Zero(t, result.Failed)
	assert.True(t, exists(e.log+".1"))
	assert.FileExists(t, filepath.Join(e.outside, "precious"))
}

// Without a daemon log there is no old one: ".1" in the current folder is someone else's.
func TestNoDaemonLogPathDeletesNothing(t *testing.T) {
	e := newEnv(t)
	t.Chdir(t.TempDir())
	write(t, ".1", "mine")
	e.log = ""
	cleanAll(t, e.manager(), web.StorageDaemonLog)
	assert.FileExists(t, ".1")
}
