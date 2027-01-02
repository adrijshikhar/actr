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

// maintenanceSupervisor returns a supervisor whose config file in cfgDir holds the given global settings.
func maintenanceSupervisor(t *testing.T, cfgDir, global string) *Supervisor {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	for _, name := range []string{"PNPM_HOME", "GOCACHE", "GOMODCACHE", "npm_config_cache",
		"npm_config_store_dir", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(name, "")
	}
	writeMaintenanceConfig(t, cfgDir, global)
	cfg, err := config.LoadSupervisorConfig(filepath.Join(cfgDir, "config.yaml"))
	require.NoError(t, err)
	s, err := NewSupervisor(cfg, "")
	require.NoError(t, err)
	return s
}

func writeMaintenanceConfig(t *testing.T, cfgDir, global string) {
	t.Helper()
	content := "version: \"1\"\nglobal:\n  max_concurrent_jobs: 1\n" + global +
		"repos:\n  aim:\n    url: https://github.com/example/aim\n"
	require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(content), 0o600))
}

// testDaemonLog is service.DaemonLogPath, which on Termux is the real log unless PREFIX is moved.
func testDaemonLog(t *testing.T, cfgDir string) string {
	t.Helper()
	t.Setenv("PREFIX", t.TempDir())
	logPath := service.DaemonLogPath(cfgDir)
	require.NoError(t, os.MkdirAll(filepath.Dir(logPath), 0o755))
	return logPath
}

func countPrunes(s *Supervisor) *atomic.Int32 {
	var calls atomic.Int32
	s.pruneCacheFn = func(context.Context, cache.PruneOptions) (*cache.PruneReport, error) {
		calls.Add(1)
		return &cache.PruneReport{}, nil
	}
	return &calls
}

const limitedCache = "  cache:\n    isolate: true\n    max_disk_mb: 1\n"

func TestRunIdleMaintenance_ReadsLimitsEachRun(t *testing.T) {
	cfgDir := t.TempDir()
	s := maintenanceSupervisor(t, cfgDir, "  cache:\n    isolate: true\n")
	calls := countPrunes(s)

	require.NoError(t, s.RunIdleMaintenance(context.Background()))
	assert.Equal(t, int32(0), calls.Load(), "no limit = no maintenance")

	writeMaintenanceConfig(t, cfgDir, limitedCache)
	require.NoError(t, s.RunIdleMaintenance(context.Background()))
	assert.Equal(t, int32(1), calls.Load(), "a new limit counts without a reload")

	writeMaintenanceConfig(t, cfgDir, "  cache:\n    max_disk_mb: -1\n")
	require.Error(t, s.RunIdleMaintenance(context.Background()))
	assert.Equal(t, int32(1), calls.Load())
	assert.False(t, s.resMgr.InMaintenance())
}

func TestRunIdleMaintenance_SkipsImmediatelyWhenBusyOrActive(t *testing.T) {
	s := maintenanceSupervisor(t, t.TempDir(), limitedCache)
	calls := countPrunes(s)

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
	s := maintenanceSupervisor(t, cfgDir, limitedCache)

	goBuild := filepath.Join(cfgDir, "_cache", "global", "go-build", "obj")
	require.NoError(t, os.MkdirAll(filepath.Dir(goBuild), 0o755))
	require.NoError(t, os.WriteFile(goBuild, make([]byte, 1200*1024), 0o644))

	require.NoError(t, s.RunIdleMaintenance(context.Background()))
	assert.NoFileExists(t, goBuild)
	assert.False(t, s.resMgr.InMaintenance())
}

func TestSupervisor_PeriodicIdleMaintenanceAndSingleflight(t *testing.T) {
	s := maintenanceSupervisor(t, t.TempDir(), limitedCache)
	s.idleMaintInterval = 20 * time.Millisecond
	calls := countPrunes(s)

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
	logPath := testDaemonLog(t, cfgDir)
	require.NoError(t, os.WriteFile(logPath, bytes.Repeat([]byte("L"), 2*1024*1024), 0o600))

	s := maintenanceSupervisor(t, cfgDir, "  retention:\n    max_daemon_log_mb: 1\n")

	require.NoError(t, s.RunIdleMaintenance(context.Background()))

	curInfo, err := os.Lstat(logPath)
	require.NoError(t, err)
	assert.Equal(t, int64(0), curInfo.Size())

	backupInfo, err := os.Lstat(logPath + ".1")
	require.NoError(t, err)
	assert.Equal(t, int64(2*1024*1024), backupInfo.Size())
	assert.False(t, s.resMgr.InMaintenance())
}

// holdAndRelease does what cache.Prune does around its renames.
func holdAndRelease(ctx context.Context, opts cache.PruneOptions) error {
	if opts.Hold == nil {
		return nil
	}
	release, err := opts.Hold(ctx)
	if err == nil {
		release()
	}
	return err
}

func TestRunIdleMaintenance_JobStartsWhileDeleting(t *testing.T) {
	s := maintenanceSupervisor(t, t.TempDir(), limitedCache)
	s.pruneCacheFn = func(ctx context.Context, opts cache.PruneOptions) (*cache.PruneReport, error) {
		require.NotNil(t, opts.Hold)
		require.NoError(t, holdAndRelease(ctx, opts))

		// The deletion of cache.Prune runs here, after the release.
		jobCtx, cancel := context.WithTimeout(ctx, time.Second)
		defer cancel()
		p, err := s.resMgr.Acquire(jobCtx)
		require.NoError(t, err, "a job must not wait for the deletion")
		p.Release()
		return &cache.PruneReport{}, nil
	}

	require.NoError(t, s.RunIdleMaintenance(context.Background()))
}

func TestRunIdleMaintenance_HoldIsBusyWhenJobOrMaintenanceRuns(t *testing.T) {
	s := maintenanceSupervisor(t, t.TempDir(), limitedCache)
	s.pruneCacheFn = func(ctx context.Context, opts cache.PruneOptions) (*cache.PruneReport, error) {
		require.NotNil(t, opts.Hold)

		// A job that started while the caches were measured.
		p, err := s.resMgr.Acquire(ctx)
		require.NoError(t, err)
		assert.ErrorIs(t, holdAndRelease(ctx, opts), cache.ErrBusy)
		p.Release()

		release, err := s.resMgr.BeginMaintenance()
		require.NoError(t, err)
		assert.ErrorIs(t, holdAndRelease(ctx, opts), cache.ErrBusy)
		release()
		return &cache.PruneReport{}, nil
	}

	require.NoError(t, s.RunIdleMaintenance(context.Background()))
}

func TestRunIdleMaintenance_RotatesDaemonLogWhileJobRuns(t *testing.T) {
	cfgDir := t.TempDir()
	logPath := testDaemonLog(t, cfgDir)
	require.NoError(t, os.WriteFile(logPath, bytes.Repeat([]byte("L"), 2*1024*1024), 0o600))
	s := maintenanceSupervisor(t, cfgDir, "  retention:\n    max_daemon_log_mb: 1\n")

	p, err := s.resMgr.Acquire(context.Background())
	require.NoError(t, err)
	defer p.Release()

	require.NoError(t, s.RunIdleMaintenance(context.Background()))
	assert.FileExists(t, logPath+".1")
}

func TestRunMaintenance_OneRepository(t *testing.T) {
	tests := []struct {
		name    string
		config  string
		deleted bool
	}{
		{"above the limit", "cache:\n  isolate: true\n  max_disk_mb: 1\n", true},
		{"no limit", "cache:\n  isolate: true\n", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfgDir := t.TempDir()
			maintenanceSupervisor(t, t.TempDir(), "") // empty HOME and cache variables
			require.NoError(t, os.WriteFile(filepath.Join(cfgDir, "config.yaml"), []byte(tt.config), 0o600))
			goBuild := filepath.Join(cfgDir, "_cache", "global", "go-build", "obj")
			require.NoError(t, os.MkdirAll(filepath.Dir(goBuild), 0o755))
			require.NoError(t, os.WriteFile(goBuild, make([]byte, 1200*1024), 0o644))

			require.NoError(t, RunMaintenance(context.Background(), cfgDir, nil))

			_, err := os.Stat(goBuild)
			assert.Equal(t, tt.deleted, os.IsNotExist(err))
		})
	}
}
