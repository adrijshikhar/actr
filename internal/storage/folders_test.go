//go:build !windows

package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func resolved(t *testing.T, path string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(path)
	require.NoError(t, err)
	return real
}

func TestRefusedWorkFolders(t *testing.T) {
	for _, tc := range []struct {
		name   string
		folder func(e *env) string
	}{
		{"root", func(*env) string { return "/" }},
		{"home", func(e *env) string { return e.home }},
		{"parent of home", func(e *env) string { return filepath.Dir(e.home) }},
		{"config dir", func(e *env) string { return e.config }},
		{"link to home", func(e *env) string {
			link := filepath.Join(e.config, "homelink")
			require.NoError(t, os.Symlink(e.home, link))
			return link
		}},
		{"no _temp", func(e *env) string { return e.outside }},
		{"linked _temp", func(e *env) string {
			require.NoError(t, os.Symlink(t.TempDir(), filepath.Join(e.outside, "_temp")))
			return e.outside
		}},
		{"missing", func(e *env) string { return filepath.Join(e.outside, "nowhere") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			folder := tc.folder(e)
			if tc.name != "no _temp" && tc.name != "linked _temp" && tc.name != "root" && tc.name != "missing" {
				require.NoError(t, os.MkdirAll(filepath.Join(folder, "_temp"), 0o755))
			}
			require.NoError(t, config.SaveRunnerConfig(e.config, &config.RunnerConfig{WorkFolder: folder}))
			folders, err := safeWorkFolders(e.config, e.home)
			require.NoError(t, err)
			assert.Empty(t, folders)
		})
	}
}

func TestSeveralRepositoriesAndConfigReadAgain(t *testing.T) {
	e := newEnv(t)
	shared := filepath.Join(filepath.Dir(e.home), "shared")
	write(t, filepath.Join(e.config, "config.yaml"), "version: \"1\"\nrepos:\n  a:\n    url: https://example.com/a\n  b:\n    url: https://example.com/b\n  c:\n    url: https://example.com/c\n")
	repos := filepath.Join(e.config, "repos")
	require.NoError(t, os.MkdirAll(filepath.Join(repos, "a/_work/_temp"), 0o755))
	require.NoError(t, os.MkdirAll(filepath.Join(shared, "_temp"), 0o755))
	for _, alias := range []string{"b", "c"} {
		require.NoError(t, config.SaveRunnerConfig(filepath.Join(repos, alias), &config.RunnerConfig{WorkFolder: shared}))
	}
	folders, err := safeWorkFolders(e.config, e.home)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{resolved(t, filepath.Join(repos, "a/_work")), resolved(t, shared)}, folders)

	require.NoError(t, os.Remove(filepath.Join(e.config, "config.yaml")))
	folders, err = safeWorkFolders(e.config, e.home)
	require.NoError(t, err)
	assert.Equal(t, []string{resolved(t, e.work)}, folders)
}

func TestBrokenConfigFailsTheCleanUp(t *testing.T) {
	e := newEnv(t)
	write(t, filepath.Join(e.config, "config.yaml"), "version: \"1\"\nrepos:\n  ../bad:\n    url: x\n")
	write(t, filepath.Join(e.work, done, "f"), "x")
	result := cleanAll(t, e.manager(), web.StorageJobFolders)
	assert.Equal(t, "failed", result.State)
	assert.FileExists(t, filepath.Join(e.work, done, "f"))
}

func TestUnreadableRunnerConfigIsNotCleaned(t *testing.T) {
	e := newEnv(t)
	write(t, filepath.Join(e.config, ".runner"), "{")
	write(t, filepath.Join(e.work, done, "f"), "x")
	m := e.manager()
	folders, err := safeWorkFolders(e.config, e.home)
	require.NoError(t, err)
	assert.Empty(t, folders)
	cleanAll(t, m, web.StorageJobFolders)
	assert.FileExists(t, filepath.Join(e.work, done, "f"))
}

func TestJobStartingBetweenSharedRenamesKeepsTheRest(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start func(e *env)
	}{
		{"job starts", func(e *env) { e.jobs = []*monitor.JobInfo{{ID: longID}} }},
		{"daemon stops answering", func(e *env) { e.snapshotErr = errors.New("timeout") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			write(t, filepath.Join(e.work, "_actions/a"), "x")
			write(t, filepath.Join(e.work, "_tool/t"), "x")
			// The first rename is done when _actions is gone.
			e.onSnapshot = func() {
				if !exists(filepath.Join(e.work, "_actions")) {
					tc.start(e)
				}
			}
			m := e.manager()
			result := m.runCleanUp(t.Context(), []web.StorageItemID{web.StorageActions, web.StorageTools})
			assert.Equal(t, "failed", result.State)
			assert.FileExists(t, filepath.Join(e.work, "_tool/t"))
		})
	}
}

func TestStaleWorkDirsLeaveTheHomeFolderAlone(t *testing.T) {
	home, configDir := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	write(t, filepath.Join(home, "_temp/abc"), "mine")
	write(t, filepath.Join(home, "notes-1a2b3c4d/f"), "mine")
	require.NoError(t, config.SaveRunnerConfig(configDir, &config.RunnerConfig{WorkFolder: home}))

	stale, err := ListStaleWorkDirs(configDir, nil)
	require.NoError(t, err)
	assert.Empty(t, stale)
	count, bytes, err := CountStaleWorkDirs(configDir, nil)
	require.NoError(t, err)
	assert.Zero(t, count)
	assert.Zero(t, bytes)
}

func TestStaleWorkDirsCountWhatIsListed(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	configDir := t.TempDir()
	write(t, filepath.Join(configDir, "_work", done, "f"), "x")
	write(t, filepath.Join(configDir, "_work/_temp", doneID, "f"), "x")
	write(t, filepath.Join(configDir, "_work/_temp/loose.txt"), "x")
	write(t, filepath.Join(configDir, "_work/notes-1a2b3c4d/f"), "x") // no _temp folder proves it

	stale, err := ListStaleWorkDirs(configDir, nil)
	require.NoError(t, err)
	require.Len(t, stale, 2)
	count, bytes, err := CountStaleWorkDirs(configDir, nil)
	require.NoError(t, err)
	assert.Equal(t, len(stale), count)
	assert.Equal(t, stale[0].Bytes+stale[1].Bytes, bytes)

	t.Setenv("HOME", "")
	_, err = ListStaleWorkDirs(configDir, nil)
	assert.Error(t, err, "without a home folder nothing is safe")
	_, _, err = CountStaleWorkDirs(configDir, nil)
	assert.Error(t, err)
}
