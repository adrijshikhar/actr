package cache

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeSizedFile(t *testing.T, path string, size int) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, make([]byte, size), 0o644))
}

func TestClean_ReadOnlyGoModAndDryRunAndFilters(t *testing.T) {
	cfgDir := t.TempDir()
	cfgYAML := `version: "1"
global:
  cache:
    isolate: true
repos:
  aim:
    url: https://github.com/example/aim
  web:
    url: https://github.com/example/web
`
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(cfgYAML), 0o600))

	cacheDir := filepath.Join(cfgDir, "_cache")
	goBuildFile := filepath.Join(cacheDir, "global", "go-build", "00", "obj")
	goModDir := filepath.Join(cacheDir, "global", "go-mod", "github.com", "pkg@v1.0.0")
	goModFile := filepath.Join(goModDir, "mod.go")
	aimCargoFile := filepath.Join(cacheDir, "repos", "aim", "cargo-target", "debug", "bin")
	webCargoFile := filepath.Join(cacheDir, "repos", "web", "cargo-target", "debug", "bin")

	npmFile := filepath.Join(cacheDir, "global", "npm", "cache.tgz")
	pnpmFile := filepath.Join(cacheDir, "global", "pnpm-store", "v3", "files", "pkg")

	writeSizedFile(t, goBuildFile, 8192)
	writeSizedFile(t, goModFile, 8192)
	writeSizedFile(t, npmFile, 4096)
	writeSizedFile(t, pnpmFile, 4096)
	writeSizedFile(t, aimCargoFile, 8192)
	writeSizedFile(t, webCargoFile, 8192)

	// Simulate read-only Go module cache directories and files (0444/0555).
	require.NoError(t, os.Chmod(goModFile, 0o444))
	require.NoError(t, os.Chmod(goModDir, 0o555))
	require.NoError(t, os.Chmod(filepath.Dir(goModDir), 0o555))
	t.Cleanup(func() {
		_ = os.Chmod(filepath.Dir(goModDir), 0o755)
		_ = os.Chmod(goModDir, 0o755)
	})

	// 1. Dry-run preserves all files and reports sizes.
	dryRep, err := Clean(context.Background(), CleanOptions{
		ConfigDir:          cfgDir,
		DryRun:             true,
		IncludeHostGoCache: true,
		HostGoEnv:          func(string) string { return "" },
		RunHostGoClean: func(context.Context) error {
			t.Fatal("RunHostGoClean must not run during dry-run")
			return nil
		},
	})
	require.NoError(t, err)
	assert.True(t, dryRep.DryRun)
	assert.False(t, dryRep.HostGoCleaned)
	assert.Len(t, dryRep.Targets, 6)
	assert.Positive(t, dryRep.TotalFreedBytes)
	assert.FileExists(t, goBuildFile)
	assert.FileExists(t, goModFile)
	assert.FileExists(t, npmFile)
	assert.FileExists(t, pnpmFile)
	assert.FileExists(t, aimCargoFile)

	// 2. Filter by --kind go-mod deletes read-only go-mod and keeps go-build & cargo.
	modRep, err := Clean(context.Background(), CleanOptions{
		ConfigDir: cfgDir,
		Kind:      "go-mod",
	})
	require.NoError(t, err)
	assert.Len(t, modRep.Targets, 1)
	assert.Equal(t, "go-mod", modRep.Targets[0].Kind)
	assert.True(t, modRep.Targets[0].Deleted)
	assert.NoFileExists(t, goModFile)
	assert.FileExists(t, goBuildFile)
	assert.FileExists(t, aimCargoFile)

	// 2b. Filter by --kind npm deletes only npm cache.
	npmRep, err := Clean(context.Background(), CleanOptions{
		ConfigDir: cfgDir,
		Kind:      "npm",
	})
	require.NoError(t, err)
	assert.Len(t, npmRep.Targets, 1)
	assert.Equal(t, "npm", npmRep.Targets[0].Kind)
	assert.NoFileExists(t, npmFile)
	assert.FileExists(t, pnpmFile)

	// 2c. Filter by --kind pnpm deletes only pnpm-store.
	pnpmRep, err := Clean(context.Background(), CleanOptions{
		ConfigDir: cfgDir,
		Kind:      "pnpm",
	})
	require.NoError(t, err)
	assert.Len(t, pnpmRep.Targets, 1)
	assert.Equal(t, "pnpm", pnpmRep.Targets[0].Kind)
	assert.NoFileExists(t, pnpmFile)

	// 3. Filter by --repo aim deletes only aim cargo-target and keeps web cargo-target.
	repoRep, err := Clean(context.Background(), CleanOptions{
		ConfigDir: cfgDir,
		Repo:      "aim",
	})
	require.NoError(t, err)
	assert.Len(t, repoRep.Targets, 1)
	assert.Equal(t, "aim", repoRep.Targets[0].Repo)
	assert.NoFileExists(t, aimCargoFile)
	assert.FileExists(t, webCargoFile)
	assert.FileExists(t, goBuildFile)

	// 4. Reject invalid combinations.
	_, err = Clean(context.Background(), CleanOptions{ConfigDir: cfgDir, Kind: "yarn"})
	assert.Error(t, err)
	_, err = Clean(context.Background(), CleanOptions{ConfigDir: cfgDir, Repo: "aim", Kind: "go-build"})
	assert.Error(t, err)
	_, err = Clean(context.Background(), CleanOptions{ConfigDir: cfgDir, Repo: "aim", Kind: "npm"})
	assert.Error(t, err)
	_, err = Clean(context.Background(), CleanOptions{ConfigDir: cfgDir, Repo: "aim", Kind: "pnpm"})
	assert.Error(t, err)
	_, err = Clean(context.Background(), CleanOptions{ConfigDir: cfgDir, Repo: "missing"})
	assert.Error(t, err)
}

func TestClean_RejectsSymlinkTargetsAndRoots(t *testing.T) {
	outside := t.TempDir()
	precious := filepath.Join(outside, "precious.txt")
	writeSizedFile(t, precious, 1024)

	t.Run("symlinked leaf target", func(t *testing.T) {
		cfgDir := t.TempDir()
		cacheDir := filepath.Join(cfgDir, "_cache")
		require.NoError(t, os.MkdirAll(filepath.Join(cacheDir, "global"), 0o755))
		require.NoError(t, os.Symlink(outside, filepath.Join(cacheDir, "global", "go-build")))

		_, err := Clean(context.Background(), CleanOptions{ConfigDir: cfgDir, Kind: "go-build"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "symlink")
		assert.FileExists(t, precious)
	})

	t.Run("symlinked cache root", func(t *testing.T) {
		cfgDir := t.TempDir()
		require.NoError(t, os.Symlink(outside, filepath.Join(cfgDir, "_cache")))

		_, err := Clean(context.Background(), CleanOptions{ConfigDir: cfgDir})
		require.Error(t, err)
		assert.Contains(t, err.Error(), "symlink")
		assert.FileExists(t, precious)
	})
}

func TestClean_IncludeHostGoCacheOptIn(t *testing.T) {
	cfgDir := t.TempDir()
	hostGoCache := filepath.Join(t.TempDir(), "host-gocache")
	writeSizedFile(t, filepath.Join(hostGoCache, "a.o"), 4096)

	called := false
	rep, err := Clean(context.Background(), CleanOptions{
		ConfigDir:          cfgDir,
		IncludeHostGoCache: true,
		HostGoEnv: func(name string) string {
			if name == "GOCACHE" {
				return hostGoCache
			}
			return ""
		},
		RunHostGoClean: func(context.Context) error {
			called = true
			return os.RemoveAll(hostGoCache)
		},
	})
	require.NoError(t, err)
	assert.True(t, called)
	assert.True(t, rep.HostGoCleaned)
	assert.Positive(t, rep.HostGoBytes)
	assert.Equal(t, rep.HostGoBytes, rep.TotalFreedBytes)
}

func TestStatus_HostHintsWhenOffAndStaleWorkDirs(t *testing.T) {
	cfgDir := t.TempDir()
	workDir := filepath.Join(cfgDir, "_work")
	doneID := "7c7c7c7c-0000-4444-8888-123456789012"
	runID := "3f2a9c1e-0000-4444-8888-123456789012"

	writeSizedFile(t, filepath.Join(workDir, engine.JobDirName("old", doneID), "out"), 4096)
	writeSizedFile(t, filepath.Join(workDir, "_temp", doneID, "tmp"), 512)
	writeSizedFile(t, filepath.Join(workDir, engine.JobDirName("live", runID), "out"), 4096)
	writeSizedFile(t, filepath.Join(workDir, "_temp", runID, "tmp"), 512)
	writeSizedFile(t, filepath.Join(cfgDir, "daemon.log"), 1024)
	writeSizedFile(t, filepath.Join(cfgDir, "history.db"), 2048)

	hostGoBuild := filepath.Join(t.TempDir(), "go-build")
	hostGoMod := filepath.Join(t.TempDir(), "go-mod")
	writeSizedFile(t, filepath.Join(hostGoBuild, "obj"), 4096)
	writeSizedFile(t, filepath.Join(hostGoMod, "pkg.go"), 4096)

	rep, err := Status(context.Background(), StatusOptions{
		ConfigDir:   cfgDir,
		LogPath:     filepath.Join(cfgDir, "daemon.log"),
		RunningJobs: []*monitor.JobInfo{{ID: runID, Name: "live"}},
		HostGoEnv: func(name string) string {
			switch name {
			case "GOCACHE":
				return hostGoBuild
			case "GOMODCACHE":
				return hostGoMod
			default:
				return ""
			}
		},
	})
	require.NoError(t, err)
	assert.False(t, rep.Isolate)
	assert.Equal(t, 1, rep.StaleWorkDirs)
	assert.Positive(t, rep.StaleWorkBytes)
	assert.Positive(t, rep.DaemonLogBytes)
	assert.Positive(t, rep.HistoryDBBytes)
	require.Len(t, rep.HostHints, 2)
	assert.Positive(t, rep.HostHints[0].Bytes)
	assert.Positive(t, rep.HostHints[1].Bytes)

	// Enable isolation -> host hints should be omitted.
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte("cache:\n  isolate: true\n"), 0o600))
	repIso, err := Status(context.Background(), StatusOptions{
		ConfigDir: cfgDir,
		HostGoEnv: func(string) string { return hostGoBuild },
	})
	require.NoError(t, err)
	assert.True(t, repIso.Isolate)
	assert.Empty(t, repIso.HostHints)
}
