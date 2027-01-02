package cache

import (
	"context"
	"errors"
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
	cfgDir := t.TempDir()
	cfgYAML := `version: "1"
global:
  cache:
    isolate: true
    max_disk_mb: 2
repos:
  oldrepo:
    url: https://github.com/example/oldrepo
  newrepo:
    url: https://github.com/example/newrepo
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
	// Removing npm (512 KiB) leaves 1.5 MiB (<= 1.7 MiB) -> stops before pnpm, cargo, go-mod!
	const halfMiB = 512 * 1024
	goBuild := filepath.Join(cacheDir, "global", "go-build", "obj")
	npmFile := filepath.Join(cacheDir, "global", "npm", "pkg.tgz")
	pnpmFile := filepath.Join(cacheDir, "global", "pnpm-store", "v3", "files", "blob")
	oldCargo := filepath.Join(cacheDir, "repos", "oldrepo", "cargo-target", "debug", "app")
	newCargo := filepath.Join(cacheDir, "repos", "newrepo", "cargo-target", "debug", "app")
	goMod := filepath.Join(cacheDir, "global", "go-mod", "mod.a")

	writeSizedFile(t, goBuild, halfMiB)
	writeSizedFile(t, npmFile, halfMiB)
	writeSizedFile(t, pnpmFile, halfMiB)
	writeSizedFile(t, oldCargo, halfMiB/2)
	writeSizedFile(t, newCargo, halfMiB/2)
	writeSizedFile(t, goMod, halfMiB)

	pnpmCalled := false
	rep, err := Prune(context.Background(), PruneOptions{
		ConfigDir:   cfgDir,
		RunningJobs: []*monitor.JobInfo{{ID: runID, Name: "live"}},
		RunPNPMPrune: func(context.Context, string) error {
			pnpmCalled = true
			return nil
		},
	})
	require.NoError(t, err)
	assert.False(t, rep.Skipped)
	assert.False(t, pnpmCalled, "should stop at <= 85% before reaching pnpm")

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
	assert.FileExists(t, oldCargo)
	assert.FileExists(t, newCargo)
	assert.FileExists(t, goMod)
	assert.LessOrEqual(t, rep.AfterBytes, rep.TargetMaxBytes)
}

func TestPrune_PNPMStorePruneFallbackAndCargoOldestFirstAndGoModLast(t *testing.T) {
	cfgDir := t.TempDir()
	cfgYAML := `version: "1"
global:
  cache:
    isolate: true
    max_disk_mb: 1
repos:
  alpha:
    url: https://github.com/example/alpha
  beta:
    url: https://github.com/example/beta
`
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(cfgYAML), 0o600))

	cacheDir := filepath.Join(cfgDir, "_cache")
	pnpmDir := filepath.Join(cacheDir, "global", "pnpm-store")
	pnpmBlob1 := filepath.Join(pnpmDir, "v3", "files", "01")
	pnpmBlob2 := filepath.Join(pnpmDir, "v3", "files", "02")
	alphaCargo := filepath.Join(cacheDir, "repos", "alpha", "cargo-target", "debug", "app")
	betaCargo := filepath.Join(cacheDir, "repos", "beta", "cargo-target", "debug", "app")
	goMod := filepath.Join(cacheDir, "global", "go-mod", "pkg@v1", "a.go")

	// Total = 1100 KiB (> 1 MiB). 85% target = 891289 bytes (~870.4 KiB).
	// Case 1: pnpm store prune removes 400 KiB -> total = 700 KiB (<= 870.4 KiB) -> keeps pnpmBlob2, cargo, go-mod.
	writeSizedFile(t, pnpmBlob1, 400*1024)
	writeSizedFile(t, pnpmBlob2, 200*1024)
	writeSizedFile(t, alphaCargo, 150*1024)
	writeSizedFile(t, betaCargo, 150*1024)
	writeSizedFile(t, goMod, 200*1024)

	now := time.Now()
	chtimesFileAndAncestors(t, alphaCargo, now.Add(-1*time.Hour))
	chtimesFileAndAncestors(t, betaCargo, now.Add(-48*time.Hour)) // older -> pruned first

	var gotStoreDir string
	rep, err := Prune(context.Background(), PruneOptions{
		ConfigDir: cfgDir,
		RunPNPMPrune: func(_ context.Context, storeDir string) error {
			gotStoreDir = storeDir
			return os.Remove(pnpmBlob1)
		},
	})
	require.NoError(t, err)
	assert.Equal(t, pnpmDir, gotStoreDir)
	assert.FileExists(t, pnpmBlob2)
	assert.FileExists(t, betaCargo)
	assert.FileExists(t, alphaCargo)
	assert.FileExists(t, goMod)
	require.Len(t, rep.Targets, 1)
	assert.Equal(t, "pnpm", rep.Targets[0].Kind)
	assert.False(t, rep.Targets[0].Deleted)

	// Case 2: bump cargo sizes so total = 200 (pnpm) + 400 (alpha) + 400 (beta) + 200 (goMod) = 1200 KiB (> 1 MiB).
	// pnpm store prune fails -> full pnpm-store wipe (200 KiB, remaining 1000 KiB > 870.4 KiB)
	// -> betaCargo (oldest, 400 KiB, remaining 600 KiB <= 870.4 KiB) -> stops before alphaCargo & go-mod!
	writeSizedFile(t, alphaCargo, 400*1024)
	writeSizedFile(t, betaCargo, 400*1024)
	chtimesFileAndAncestors(t, alphaCargo, now.Add(-1*time.Hour))
	chtimesFileAndAncestors(t, betaCargo, now.Add(-48*time.Hour))

	rep2, err := Prune(context.Background(), PruneOptions{
		ConfigDir: cfgDir,
		RunPNPMPrune: func(context.Context, string) error {
			return errors.New("pnpm failed")
		},
	})
	require.NoError(t, err)
	require.Len(t, rep2.Targets, 2)
	assert.Equal(t, "pnpm", rep2.Targets[0].Kind)
	assert.True(t, rep2.Targets[0].Deleted)
	assert.Equal(t, "cargo", rep2.Targets[1].Kind)
	assert.Equal(t, "beta", rep2.Targets[1].Repo)
	assert.NoFileExists(t, pnpmBlob2)
	assert.NoFileExists(t, betaCargo)
	assert.FileExists(t, alphaCargo)
	assert.FileExists(t, goMod)

	// Case 3: min_free_gb triggers pruning remaining alphaCargo then go-mod last.
	rep3, err := Prune(context.Background(), PruneOptions{
		ConfigDir: cfgDir,
		MinFreeGB: 10,
		DiskFreeFn: func(string) (uint64, error) {
			return 1024, nil // always below 10 GiB
		},
	})
	require.NoError(t, err)
	require.Len(t, rep3.Targets, 2)
	assert.Equal(t, "cargo", rep3.Targets[0].Kind)
	assert.Equal(t, "alpha", rep3.Targets[0].Repo)
	assert.Equal(t, "go-mod", rep3.Targets[1].Kind)
	assert.NoFileExists(t, alphaCargo)
	assert.NoFileExists(t, goMod)
}

func TestPrune_MaxAgeDaysSkipsPNPMAndGoMod(t *testing.T) {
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
	pnpm := filepath.Join(cacheDir, "global", "pnpm-store", "v3", "files", "blob")
	goMod := filepath.Join(cacheDir, "global", "go-mod", "mod.go")
	cargo := filepath.Join(cacheDir, "repos", "aim", "cargo-target", "debug", "app")

	for _, f := range []string{oldWorkFile, oldWorkTemp, goBuild, npm, pnpm, goMod, cargo} {
		writeSizedFile(t, f, 4096)
	}
	chtimesFileAndAncestors(t, oldWorkDir, oldTime)
	chtimesFileAndAncestors(t, oldWorkFile, oldTime)
	chtimesFileAndAncestors(t, goBuild, oldTime)
	chtimesFileAndAncestors(t, npm, freshTime) // fresh -> kept
	chtimesFileAndAncestors(t, pnpm, oldTime)  // content-addressable -> never age-deleted
	chtimesFileAndAncestors(t, goMod, oldTime) // go-mod -> never age-deleted
	chtimesFileAndAncestors(t, cargo, oldTime)

	rep, err := Prune(context.Background(), PruneOptions{
		ConfigDir: cfgDir,
		Now:       func() time.Time { return now },
	})
	require.NoError(t, err)
	assert.NoFileExists(t, oldWorkFile)
	assert.NoFileExists(t, goBuild)
	assert.NoFileExists(t, cargo)
	assert.FileExists(t, npm)
	assert.FileExists(t, pnpm)
	assert.FileExists(t, goMod)
	require.Len(t, rep.Targets, 3)
}

func TestPrune_MinFreeGBStopsAfterStaleWork(t *testing.T) {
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
