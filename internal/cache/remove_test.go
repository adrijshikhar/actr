package cache

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/storage"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// limitedSetup writes a config with one limit and fills the four caches.
func limitedSetup(t *testing.T, limit string) (cfgDir string, files map[string]string) {
	t.Helper()
	isolateHostCaches(t)
	cfgDir = t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte("cache:\n  "+limit+"\n"), 0o600))
	files = map[string]string{}
	for _, kind := range config.CacheKinds {
		files[kind] = filepath.Join(cfgDir, "_cache", "global", kind, "f")
		writeSizedFile(t, files[kind], 600*1024)
	}
	return cfgDir, files
}

func assertAllExist(t *testing.T, files map[string]string) {
	t.Helper()
	for _, file := range files {
		assert.FileExists(t, file)
	}
}

// holdRecorder counts holds and releases; during runs when the hold is released.
type holdRecorder struct {
	held, released int
	err            error
	during         func()
}

func (h *holdRecorder) hold(context.Context) (func(), error) {
	h.held++
	if h.err != nil {
		return nil, h.err
	}
	return func() {
		h.released++
		if h.during != nil {
			h.during()
		}
	}, nil
}

func TestPrune_BusyDeletesNothing(t *testing.T) {
	cfgDir, files := limitedSetup(t, "max_disk_mb: 1\n  max_age_days: 1")
	id := "eeee5555-0000-4444-8888-123456789012"
	job := filepath.Join(cfgDir, "_work", engine.JobDirName("old", id), "out")
	files["job"] = job
	writeSizedFile(t, job, 4096)
	writeSizedFile(t, filepath.Join(cfgDir, "_work", "_temp", id, "t"), 16)

	h := &holdRecorder{err: errors.Join(ErrBusy)}
	rep, err := Prune(context.Background(), PruneOptions{
		ConfigDir: cfgDir, Hold: h.hold,
		Now: func() time.Time { return time.Now().AddDate(0, 0, 30) },
	})
	require.NoError(t, err)
	assert.True(t, rep.Skipped)
	assert.Empty(t, rep.Targets)
	assert.Equal(t, 1, h.held)
	assertAllExist(t, files)
}

func TestPrune_OtherHoldErrorDeletesNothing(t *testing.T) {
	cfgDir, files := limitedSetup(t, "max_disk_mb: 1")
	h := &holdRecorder{err: errors.New("no answer")}
	_, err := Prune(context.Background(), PruneOptions{ConfigDir: cfgDir, Hold: h.hold})
	require.ErrorContains(t, err, "no answer")
	assertAllExist(t, files)
}

func TestPrune_NothingToDeleteTakesNoHold(t *testing.T) {
	cfgDir, files := limitedSetup(t, "max_disk_mb: 100")
	h := &holdRecorder{}
	_, err := Prune(context.Background(), PruneOptions{ConfigDir: cfgDir, Hold: h.hold})
	require.NoError(t, err)
	assert.Zero(t, h.held)
	assertAllExist(t, files)
}

// A job that starts after the release gets a new cache, which must stay.
func TestPruneAndClean_KeepTheCacheOfAJobThatStartsAfterTheRename(t *testing.T) {
	for name, run := range map[string]func(cfgDir string, h Hold) error{
		"prune": func(cfgDir string, h Hold) error {
			_, err := Prune(context.Background(), PruneOptions{ConfigDir: cfgDir, Hold: h})
			return err
		},
		"clean": func(cfgDir string, h Hold) error {
			_, err := Clean(context.Background(), CleanOptions{ConfigDir: cfgDir, Hold: h})
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			cfgDir, files := limitedSetup(t, "max_disk_mb: 1")
			fresh := filepath.Join(filepath.Dir(files["go-build"]), "fresh")
			h := &holdRecorder{during: func() { writeSizedFile(t, fresh, 16) }}
			require.NoError(t, run(cfgDir, h.hold))
			assert.Equal(t, 1, h.released)
			assert.FileExists(t, fresh)
			assert.NoFileExists(t, files["go-build"])
			assert.Empty(t, storage.SetAsideLeftovers(filepath.Join(cfgDir, "_cache", "global")))
		})
	}
}

func TestPrune_SymlinksInACacheDoNotStopItAndTargetsSurvive(t *testing.T) {
	cfgDir, files := limitedSetup(t, "max_age_days: 7")
	outside := filepath.Join(t.TempDir(), "precious")
	writeSizedFile(t, outside, 16)
	npm := filepath.Dir(files["npm"])
	require.NoError(t, os.Symlink(outside, filepath.Join(npm, "file-link")))
	require.NoError(t, os.Symlink(filepath.Dir(outside), filepath.Join(npm, "dir-link")))
	// A read-only folder makes the delete change permissions, which must not follow links either.
	require.NoError(t, os.Chmod(npm, 0o555))
	t.Cleanup(func() { _ = os.Chmod(npm, 0o755) })

	_, err := Prune(context.Background(), PruneOptions{
		ConfigDir: cfgDir,
		Now:       func() time.Time { return time.Now().AddDate(0, 0, 30) },
	})
	require.NoError(t, err)
	assert.NoFileExists(t, files["npm"])
	assert.NoFileExists(t, files["go-build"])
	assert.FileExists(t, outside)
}

func TestPruneAndClean_DeleteLeftoversOfAnEarlierPass(t *testing.T) {
	cfgDir, _ := limitedSetup(t, "max_disk_mb: 100")
	global := filepath.Join(cfgDir, "_cache", "global")
	leftover := filepath.Join(global, ".npm.delete-0123456789abcdef", "f")
	writeSizedFile(t, leftover, 4096)

	foreign := filepath.Join(global, ".npm.backup.delete-0123456789abcdef", "f")
	writeSizedFile(t, foreign, 16)

	rep, err := Prune(context.Background(), PruneOptions{ConfigDir: cfgDir})
	require.NoError(t, err)
	assert.NoFileExists(t, leftover)
	assert.FileExists(t, foreign)
	assert.Positive(t, rep.TotalFreedBytes)

	writeSizedFile(t, leftover, 4096)
	_, err = Clean(context.Background(), CleanOptions{ConfigDir: cfgDir})
	require.NoError(t, err)
	assert.NoFileExists(t, leftover)
}

func TestPruneAndClean_GoOnAfterARefusedCache(t *testing.T) {
	for name, run := range map[string]func(cfgDir string) (int, error){
		"prune": func(cfgDir string) (int, error) {
			rep, err := Prune(context.Background(), PruneOptions{ConfigDir: cfgDir})
			if rep == nil {
				return 0, err
			}
			return len(rep.Targets), err
		},
		"clean": func(cfgDir string) (int, error) {
			rep, err := Clean(context.Background(), CleanOptions{ConfigDir: cfgDir})
			if rep == nil {
				return 0, err
			}
			return len(rep.Targets), err
		},
	} {
		t.Run(name, func(t *testing.T) {
			cfgDir, files := limitedSetup(t, "max_disk_mb: 1")
			outside := t.TempDir()
			precious := filepath.Join(outside, "precious")
			writeSizedFile(t, precious, 16)
			goBuild := filepath.Dir(files["go-build"])
			require.NoError(t, os.RemoveAll(goBuild))
			require.NoError(t, os.Symlink(outside, goBuild))

			n, err := run(cfgDir)
			require.ErrorContains(t, err, "symlink")
			assert.Positive(t, n)
			assert.NoFileExists(t, files["npm"])
			assert.FileExists(t, precious)
		})
	}
}

func TestClean_BusyRefusesBeforeAnyDelete(t *testing.T) {
	cfgDir, files := limitedSetup(t, "max_disk_mb: 1")
	leftover := filepath.Join(cfgDir, "_cache", "global", ".npm.delete-0123456789abcdef", "f")
	writeSizedFile(t, leftover, 16)
	files["leftover"] = leftover
	h := &holdRecorder{err: errors.Join(ErrBusy)}

	rep, err := Clean(context.Background(), CleanOptions{
		ConfigDir: cfgDir, Hold: h.hold, IncludeHostGoCache: true,
		HostGoEnv: func(string) string { return "" },
		RunHostGoClean: func(context.Context) error {
			t.Fatal("go clean must not run while a job runs")
			return nil
		},
	})
	require.ErrorIs(t, err, ErrBusy)
	assert.Nil(t, rep)
	assertAllExist(t, files)
}

func TestClean_DryRunTakesNoHoldAndCountsHostGoCache(t *testing.T) {
	isolateHostCaches(t)
	host := filepath.Join(t.TempDir(), "gocache")
	writeSizedFile(t, filepath.Join(host, "a.o"), 4096)
	h := &holdRecorder{}

	rep, err := Clean(context.Background(), CleanOptions{
		ConfigDir: t.TempDir(), DryRun: true, Hold: h.hold, IncludeHostGoCache: true,
		HostGoEnv: func(string) string { return host },
	})
	require.NoError(t, err)
	assert.Zero(t, h.held)
	assert.Positive(t, rep.HostGoBytes)
	assert.Equal(t, rep.HostGoBytes, rep.TotalFreedBytes)
}

func TestDecide_AgeUsesCalendarDays(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	require.NoError(t, err)
	// The clocks went forward on 28 March, so seven days before are only 167 hours.
	now := time.Date(2027, 3, 29, 12, 0, 0, 0, berlin)
	caches := []measuredCache{{kind: "npm", bytes: 1, newest: time.Date(2027, 3, 22, 11, 30, 0, 0, berlin)}}
	_, kinds := decide(config.ResolvedCacheConfig{MaxAgeDays: 7}, nil, caches, 0, now)
	assert.Equal(t, []string{"npm"}, kinds)
}

// The rule: actr never deletes the computer's own caches by itself.
func TestPrune_NeverTouchesTheCachesOfTheComputer(t *testing.T) {
	cfgDir, files := limitedSetup(t, "max_disk_mb: 1\n  max_age_days: 1\n  min_free_gb: 1000000\n  isolate: true")
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	for _, dir := range []string{
		"Library/Caches/go-build", ".cache/go-build", "go/pkg/mod", ".npm/_cacache",
		"Library/pnpm/store", ".local/share/pnpm/store", "Library/Caches/pnpm", ".cache/pnpm",
	} {
		writeSizedFile(t, filepath.Join(home, dir, "f"), 4096)
	}
	before := snapshotTree(t, home)

	_, err = Prune(context.Background(), PruneOptions{
		ConfigDir: cfgDir,
		Now:       func() time.Time { return time.Now().AddDate(1, 0, 0) },
	})
	require.NoError(t, err)
	assert.NoFileExists(t, files["go-mod"])
	assert.Equal(t, before, snapshotTree(t, home))
}

// snapshotTree maps every entry below root to its mode, time and content.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	tree := map[string]string{}
	require.NoError(t, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		value := info.Mode().String() + info.ModTime().String()
		if !entry.IsDir() {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			value += string(data)
		}
		tree[path] = value
		return nil
	}))
	return tree
}
