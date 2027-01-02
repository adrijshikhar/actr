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
	logPath := service.DaemonLogPath(cfgDir)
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
