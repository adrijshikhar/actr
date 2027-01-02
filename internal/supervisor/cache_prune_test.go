package supervisor

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/cache"
	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func boolPtr(v bool) *bool    { return &v }
func int64Ptr(v int64) *int64 { return &v }

func TestRunIdleMaintenance_SkipsWhenDisabledOrNoThreshold(t *testing.T) {
	cfgDir := t.TempDir()
	cfg := &config.SupervisorConfig{
		Version:   "1",
		ConfigDir: cfgDir,
		Global: config.GlobalConfig{
			MaxConcurrentJobs: 1,
			Cache: config.CacheYAMLConfig{
				Isolate:     boolPtr(true),
				PruneOnIdle: boolPtr(false),
				MaxDiskMB:   int64Ptr(1),
			},
		},
		Repos: map[string]config.RepoConfig{
			"aim": {URL: "https://github.com/example/aim", ConfigDir: filepath.Join(cfgDir, "repos", "aim")},
		},
	}

	s, err := NewSupervisor(cfg, "")
	require.NoError(t, err)

	var calls atomic.Int32
	s.pruneCacheFn = func(context.Context, cache.PruneOptions) (*cache.PruneReport, error) {
		calls.Add(1)
		return &cache.PruneReport{}, nil
	}

	require.NoError(t, s.RunIdleMaintenance(context.Background()))
	assert.Equal(t, int32(0), calls.Load())

	// Enable PruneOnIdle without any threshold > 0 -> still skips.
	cfg.Global.Cache.PruneOnIdle = boolPtr(true)
	cfg.Global.Cache.MaxDiskMB = int64Ptr(0)
	require.NoError(t, s.Reload(cfg))
	require.NoError(t, s.RunIdleMaintenance(context.Background()))
	assert.Equal(t, int32(0), calls.Load())
}

func TestRunIdleMaintenance_SkipsImmediatelyWhenBusyOrActive(t *testing.T) {
	cfgDir := t.TempDir()
	cfg := &config.SupervisorConfig{
		Version:   "1",
		ConfigDir: cfgDir,
		Global: config.GlobalConfig{
			MaxConcurrentJobs: 1,
			Cache: config.CacheYAMLConfig{
				Isolate:     boolPtr(true),
				PruneOnIdle: boolPtr(true),
				MaxDiskMB:   int64Ptr(1),
			},
		},
		Repos: map[string]config.RepoConfig{
			"aim": {URL: "https://github.com/example/aim", ConfigDir: filepath.Join(cfgDir, "repos", "aim")},
		},
	}

	s, err := NewSupervisor(cfg, "")
	require.NoError(t, err)

	var calls atomic.Int32
	s.pruneCacheFn = func(context.Context, cache.PruneOptions) (*cache.PruneReport, error) {
		calls.Add(1)
		return &cache.PruneReport{}, nil
	}

	// Busy job -> returns immediately without running prune or blocking.
	p, err := s.resMgr.Acquire(context.Background())
	require.NoError(t, err)
	start := time.Now()
	require.NoError(t, s.RunIdleMaintenance(context.Background()))
	assert.Less(t, time.Since(start), 100*time.Millisecond)
	assert.Equal(t, int32(0), calls.Load())
	p.Release()

	// Maintenance already held -> returns immediately.
	release, err := s.resMgr.BeginMaintenance()
	require.NoError(t, err)
	require.NoError(t, s.RunIdleMaintenance(context.Background()))
	assert.Equal(t, int32(0), calls.Load())
	release()

	// Idle -> acquires maintenance gate, runs prune, and releases gate.
	require.NoError(t, s.RunIdleMaintenance(context.Background()))
	assert.Equal(t, int32(1), calls.Load())
	assert.False(t, s.resMgr.InMaintenance())
}

func TestRunIdleMaintenance_PrunesOnDiskAndReleasesGate(t *testing.T) {
	cfgDir := t.TempDir()
	cfgYAML := `version: "1"
global:
  max_concurrent_jobs: 1
  cache:
    isolate: true
    prune_on_idle: true
    max_disk_mb: 1
repos:
  aim:
    url: https://github.com/example/aim
`
	cfgPath := filepath.Join(cfgDir, "config.yaml")
	require.NoError(t, os.WriteFile(cfgPath, []byte(cfgYAML), 0o600))

	cfg, err := config.LoadSupervisorConfig(cfgPath)
	require.NoError(t, err)

	goBuild := filepath.Join(cfgDir, "_cache", "global", "go-build", "obj")
	require.NoError(t, os.MkdirAll(filepath.Dir(goBuild), 0o755))
	require.NoError(t, os.WriteFile(goBuild, make([]byte, 1200*1024), 0o644))

	s, err := NewSupervisor(cfg, "")
	require.NoError(t, err)

	require.NoError(t, s.RunIdleMaintenance(context.Background()))
	assert.NoFileExists(t, goBuild)
	assert.False(t, s.resMgr.InMaintenance())
}

func TestSupervisor_PeriodicIdleMaintenanceAndSingleflight(t *testing.T) {
	cfgDir := t.TempDir()
	cfg := &config.SupervisorConfig{
		Version:   "1",
		ConfigDir: cfgDir,
		Global: config.GlobalConfig{
			MaxConcurrentJobs: 1,
			Cache: config.CacheYAMLConfig{
				Isolate:     boolPtr(true),
				PruneOnIdle: boolPtr(true),
				MaxDiskMB:   int64Ptr(1),
			},
		},
		Repos: map[string]config.RepoConfig{
			"aim": {URL: "https://github.com/example/aim", ConfigDir: filepath.Join(cfgDir, "repos", "aim")},
		},
	}

	s, err := NewSupervisor(cfg, "")
	require.NoError(t, err)
	s.idleMaintInterval = 20 * time.Millisecond

	var calls atomic.Int32
	s.pruneCacheFn = func(context.Context, cache.PruneOptions) (*cache.PruneReport, error) {
		calls.Add(1)
		return &cache.PruneReport{}, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- s.Start(ctx)
	}()

	require.Eventually(t, func() bool {
		return calls.Load() >= 2
	}, 2*time.Second, 10*time.Millisecond)

	cancel()
	require.NoError(t, <-done)
}

func TestRunIdleMaintenance_RotatesDaemonLog(t *testing.T) {
	cfgDir := t.TempDir()
	logPath := service.DaemonLogPath(cfgDir)
	require.NoError(t, os.WriteFile(logPath, bytes.Repeat([]byte("L"), 2*1024*1024), 0o600))

	cfg := &config.SupervisorConfig{
		Version:   "1",
		ConfigDir: cfgDir,
		Global: config.GlobalConfig{
			MaxConcurrentJobs: 1,
			Retention: config.RetentionYAMLConfig{
				MaxDaemonLogMB: int64Ptr(1),
			},
		},
		Repos: map[string]config.RepoConfig{
			"aim": {URL: "https://github.com/example/aim", ConfigDir: filepath.Join(cfgDir, "repos", "aim")},
		},
	}

	s, err := NewSupervisor(cfg, "")
	require.NoError(t, err)

	require.NoError(t, s.RunIdleMaintenance(context.Background()))

	curInfo, err := os.Lstat(logPath)
	require.NoError(t, err)
	assert.Equal(t, int64(0), curInfo.Size())

	backupInfo, err := os.Lstat(logPath + ".1")
	require.NoError(t, err)
	assert.Equal(t, int64(2*1024*1024), backupInfo.Size())
	assert.False(t, s.resMgr.InMaintenance())
}
