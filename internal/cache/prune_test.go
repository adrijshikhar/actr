package cache

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func chtimesFileAndAncestors(t *testing.T, path string, when time.Time) {
	t.Helper()
	require.NoError(t, os.Chtimes(path, when, when))
}

func TestPrune_NoThresholdsIsNoop(t *testing.T) {
	isolateHostCaches(t)
	cfgDir := t.TempDir()
	goBuild := filepath.Join(cfgDir, "_cache", "global", "go-build", "a.o")
	writeSizedFile(t, goBuild, 4096)

	rep, err := Prune(context.Background(), PruneOptions{ConfigDir: cfgDir})
	require.NoError(t, err)
	assert.True(t, rep.Skipped)
	assert.Empty(t, rep.Targets)
	assert.FileExists(t, goBuild)
}

func TestPrune_DeterministicRebuildCostOrderAnd85PercentStop(t *testing.T) {
	isolateHostCaches(t)
	cfgDir := t.TempDir()
	cfgYAML := `version: "1"
global:
  cache:
    isolate: true
    max_disk_mb: 2
repos:
  oldrepo:
    url: https://github.com/example/oldrepo
`
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(cfgYAML), 0o600))

	cacheDir := filepath.Join(cfgDir, "_cache")
	workDir := filepath.Join(cfgDir, "repos", "oldrepo", "_work")

	doneID := "aaaa1111-0000-4444-8888-123456789012"
	runID := "bbbb2222-0000-4444-8888-123456789012"
	doneWork := filepath.Join(workDir, engine.JobDirName("done", doneID), "out")
	doneTemp := filepath.Join(workDir, "_temp", doneID, "t")
	liveWork := filepath.Join(workDir, engine.JobDirName("live", runID), "out")
	liveTemp := filepath.Join(workDir, "_temp", runID, "t")
	writeSizedFile(t, doneWork, 64*1024)
	writeSizedFile(t, doneTemp, 1024)
	writeSizedFile(t, liveWork, 64*1024)
	writeSizedFile(t, liveTemp, 1024)

	// Total cache = 2.5 MiB (> 2 MiB max_disk_mb). 85% target = 1.7 MiB (1782579 bytes).
	// Removing go-build (512 KiB) leaves 2.0 MiB (> 1.7 MiB).
	// Removing npm (512 KiB) leaves 1.5 MiB (<= 1.7 MiB) -> stops before pnpm, go-mod!
	const halfMiB = 512 * 1024
	goBuild := filepath.Join(cacheDir, "global", "go-build", "obj")
	npmFile := filepath.Join(cacheDir, "global", "npm", "pkg.tgz")
	pnpmFile := filepath.Join(cacheDir, "global", "pnpm", "v3", "files", "blob")
	goMod := filepath.Join(cacheDir, "global", "go-mod", "mod.a")

	writeSizedFile(t, goBuild, halfMiB)
	writeSizedFile(t, npmFile, halfMiB)
	writeSizedFile(t, pnpmFile, halfMiB)
	writeSizedFile(t, goMod, 2*halfMiB)

	rep, err := Prune(context.Background(), PruneOptions{
		ConfigDir:   cfgDir,
		RunningJobs: []*monitor.JobInfo{{ID: runID, Name: "live"}},
	})
	require.NoError(t, err)
	assert.False(t, rep.Skipped)

	// Order: stale work -> go-build -> npm.
	require.Len(t, rep.Targets, 3)
	assert.Equal(t, "work", rep.Targets[0].Kind)
	assert.Equal(t, "go-build", rep.Targets[1].Kind)
	assert.Equal(t, "npm", rep.Targets[2].Kind)

	assert.NoFileExists(t, doneWork)
	assert.NoFileExists(t, doneTemp)
	assert.FileExists(t, liveWork)
	assert.FileExists(t, liveTemp)
	assert.NoFileExists(t, goBuild)
	assert.NoFileExists(t, npmFile)
	assert.FileExists(t, pnpmFile)
	assert.FileExists(t, goMod)
	assert.LessOrEqual(t, rep.AfterBytes, rep.TargetMaxBytes)
}

func TestPrune_PNPMWholeThenGoModLast(t *testing.T) {
	isolateHostCaches(t)
	cfgDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte("cache:\n  max_disk_mb: 1\n"), 0o600))

	global := filepath.Join(cfgDir, "_cache", "global")
	pnpmBlob := filepath.Join(global, "pnpm", "v3", "files", "01")
	goMod := filepath.Join(global, "go-mod", "pkg@v1", "a.go")

	// 1200 KiB > 1 MiB; deleting the pnpm store leaves 600 KiB, below the 85% target.
	writeSizedFile(t, pnpmBlob, 600*1024)
	writeSizedFile(t, goMod, 600*1024)

	rep, err := Prune(context.Background(), PruneOptions{ConfigDir: cfgDir})
	require.NoError(t, err)
	require.Len(t, rep.Targets, 1)
	assert.Equal(t, "pnpm", rep.Targets[0].Kind)
	assert.True(t, rep.Targets[0].Deleted)
	assert.NoFileExists(t, pnpmBlob)
	assert.FileExists(t, goMod)

	rep, err = Prune(context.Background(), PruneOptions{
		ConfigDir:  cfgDir,
		MinFreeGB:  10,
		DiskFreeFn: func(string) (uint64, error) { return 1024, nil },
	})
	require.NoError(t, err)
	require.Len(t, rep.Targets, 1)
	assert.Equal(t, "go-mod", rep.Targets[0].Kind)
	assert.NoFileExists(t, goMod)
}

func TestPrune_MaxAgeDaysSkipsPNPMAndGoMod(t *testing.T) {
	isolateHostCaches(t)
	cfgDir := t.TempDir()
	cfgYAML := `version: "1"
global:
  cache:
    isolate: true
    max_age_days: 7
repos:
  aim:
    url: https://github.com/example/aim
`
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(cfgYAML), 0o600))

	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	oldTime := now.Add(-10 * 24 * time.Hour)
	freshTime := now.Add(-2 * 24 * time.Hour)

	cacheDir := filepath.Join(cfgDir, "_cache")
	workDir := filepath.Join(cfgDir, "repos", "aim", "_work")
	oldWorkID := "cccc3333-0000-4444-8888-123456789012"
	oldWorkDir := filepath.Join(workDir, engine.JobDirName("old", oldWorkID))
	oldWorkFile := filepath.Join(oldWorkDir, "out")
	oldWorkTemp := filepath.Join(workDir, "_temp", oldWorkID, "t")

	goBuild := filepath.Join(cacheDir, "global", "go-build", "a.o")
	npm := filepath.Join(cacheDir, "global", "npm", "a.tgz")
	pnpm := filepath.Join(cacheDir, "global", "pnpm", "v3", "files", "blob")
	goMod := filepath.Join(cacheDir, "global", "go-mod", "mod.go")

	for _, f := range []string{oldWorkFile, oldWorkTemp, goBuild, npm, pnpm, goMod} {
		writeSizedFile(t, f, 4096)
	}
	chtimesFileAndAncestors(t, oldWorkDir, oldTime)
	chtimesFileAndAncestors(t, oldWorkFile, oldTime)
	chtimesFileAndAncestors(t, goBuild, oldTime)
	chtimesFileAndAncestors(t, npm, freshTime) // fresh -> kept
	chtimesFileAndAncestors(t, pnpm, oldTime)  // content-addressable -> never age-deleted
	chtimesFileAndAncestors(t, goMod, oldTime) // go-mod -> never age-deleted

	rep, err := Prune(context.Background(), PruneOptions{
		ConfigDir: cfgDir,
		Now:       func() time.Time { return now },
	})
	require.NoError(t, err)
	assert.NoFileExists(t, oldWorkFile)
	assert.NoFileExists(t, goBuild)
	assert.FileExists(t, npm)
	assert.FileExists(t, pnpm)
	assert.FileExists(t, goMod)
	require.Len(t, rep.Targets, 2)
}

func TestPrune_MinFreeGBStopsAfterStaleWork(t *testing.T) {
	isolateHostCaches(t)
	cfgDir := t.TempDir()
	cfgYAML := `cache:
  isolate: true
  min_free_gb: 10
`
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(cfgYAML), 0o600))

	doneID := "dddd4444-0000-4444-8888-123456789012"
	staleWork := filepath.Join(cfgDir, "_work", engine.JobDirName("old", doneID), "out")
	staleTemp := filepath.Join(cfgDir, "_work", "_temp", doneID, "t")
	goBuild := filepath.Join(cfgDir, "_cache", "global", "go-build", "a.o")
	writeSizedFile(t, staleWork, 8192)
	writeSizedFile(t, staleTemp, 512)
	writeSizedFile(t, goBuild, 8192)

	checks := 0
	rep, err := Prune(context.Background(), PruneOptions{
		ConfigDir: cfgDir,
		DiskFreeFn: func(string) (uint64, error) {
			checks++
			if checks == 1 {
				return 9 * 1024 * 1024 * 1024, nil // below 10 GiB before stale _work cleanup
			}
			return 11 * 1024 * 1024 * 1024, nil // satisfied after stale _work cleanup
		},
	})
	require.NoError(t, err)
	assert.NoFileExists(t, staleWork)
	assert.FileExists(t, goBuild, "go-build should remain when min_free_gb is already satisfied")
	require.Len(t, rep.Targets, 1)
	assert.Equal(t, "work", rep.Targets[0].Kind)
}
