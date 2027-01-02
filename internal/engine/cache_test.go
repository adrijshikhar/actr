package engine

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/driver"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type namedMockDriver struct {
	*mockDriver
	name string
}

func (n *namedMockDriver) Name() string {
	return n.name
}

func TestCoordinator_CacheIsolation_DefaultOff(t *testing.T) {
	workDir := t.TempDir()
	cacheDir := filepath.Join(t.TempDir(), "_cache")
	drv := &namedMockDriver{mockDriver: &mockDriver{}, name: "host"}

	coord := NewCoordinator(drv, nil, workDir).
		WithRepoAlias("aim")

	job := &protocol.JobSpecification{
		JobID: "job-1",
		Steps: []protocol.JobStep{
			{ID: "s1", Type: "script", Inputs: map[string]string{"script": "echo ok"}},
		},
	}

	resp, err := coord.ExecuteJob(context.Background(), job, "", "")
	require.NoError(t, err)
	require.Equal(t, "success", resp.Conclusion)
	require.NotNil(t, drv.preparedJob)

	assert.NotContains(t, drv.preparedJob.Environment, "GOCACHE")
	assert.NotContains(t, drv.preparedJob.Environment, "GOMODCACHE")
	assert.NotContains(t, drv.preparedJob.Environment, "CARGO_TARGET_DIR")
	assert.NotContains(t, drv.preparedJob.Environment, "npm_config_cache")
	assert.NotContains(t, drv.preparedJob.Environment, "PNPM_STORE_DIR")
	_, statErr := os.Stat(cacheDir)
	assert.True(t, os.IsNotExist(statErr))
}

func TestCoordinator_CacheIsolation_HostDriverInjectsAndCreates0700(t *testing.T) {
	baseDir := t.TempDir()
	workDir := filepath.Join(baseDir, "_work")
	drv := &namedMockDriver{mockDriver: &mockDriver{}, name: "host"}

	iso := true
	cacheCfg, err := config.ResolveCacheConfig(baseDir, config.CacheYAMLConfig{Isolate: &iso})
	require.NoError(t, err)

	coord := NewCoordinator(drv, nil, workDir).
		WithRepoAlias("aim").
		WithCacheConfig(cacheCfg)

	job := &protocol.JobSpecification{
		JobID: "job-2",
		Steps: []protocol.JobStep{
			{ID: "s1", Type: "script", Inputs: map[string]string{"script": "echo ok"}},
		},
	}

	resp, err := coord.ExecuteJob(context.Background(), job, "", "")
	require.NoError(t, err)
	require.Equal(t, "success", resp.Conclusion)
	require.NotNil(t, drv.preparedJob)

	expectedGoBuild := filepath.Join(baseDir, "_cache", "global", "go-build")
	expectedGoMod := filepath.Join(baseDir, "_cache", "global", "go-mod")
	expectedCargo := filepath.Join(baseDir, "_cache", "repos", "aim", "cargo-target")
	expectedNPM := filepath.Join(baseDir, "_cache", "global", "npm")
	expectedPNPM := filepath.Join(baseDir, "_cache", "global", "pnpm-store")

	assert.Equal(t, expectedGoBuild, drv.preparedJob.Environment["GOCACHE"])
	assert.Equal(t, expectedGoMod, drv.preparedJob.Environment["GOMODCACHE"])
	assert.Equal(t, expectedCargo, drv.preparedJob.Environment["CARGO_TARGET_DIR"])
	assert.Equal(t, expectedNPM, drv.preparedJob.Environment["npm_config_cache"])
	assert.Equal(t, expectedPNPM, drv.preparedJob.Environment["PNPM_STORE_DIR"])

	for _, dir := range []string{expectedGoBuild, expectedGoMod, expectedCargo, expectedNPM, expectedPNPM} {
		info, err := os.Stat(dir)
		require.NoError(t, err)
		assert.True(t, info.IsDir())
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	}
}

func TestCoordinator_CacheIsolation_DockerDriverSkips(t *testing.T) {
	baseDir := t.TempDir()
	workDir := filepath.Join(baseDir, "_work")
	hostDrv := &namedMockDriver{mockDriver: &mockDriver{}, name: "host"}
	dockerDrv := &namedMockDriver{mockDriver: &mockDriver{}, name: "docker"}

	iso := true
	cacheCfg, err := config.ResolveCacheConfig(baseDir, config.CacheYAMLConfig{Isolate: &iso})
	require.NoError(t, err)

	// Case 1: primary driver is docker
	coord1 := NewCoordinator(dockerDrv, nil, workDir).
		WithRepoAlias("aim").
		WithCacheConfig(cacheCfg)

	resp, err := coord1.ExecuteJob(context.Background(), &protocol.JobSpecification{
		JobID: "job-docker-1",
		Steps: []protocol.JobStep{{ID: "s1", Type: "script", Inputs: map[string]string{"script": "echo ok"}}},
	}, "", "")
	require.NoError(t, err)
	require.Equal(t, "success", resp.Conclusion)
	assert.NotContains(t, dockerDrv.preparedJob.Environment, "GOCACHE")
	assert.NotContains(t, dockerDrv.preparedJob.Environment, "GOMODCACHE")
	assert.NotContains(t, dockerDrv.preparedJob.Environment, "CARGO_TARGET_DIR")
	assert.NotContains(t, dockerDrv.preparedJob.Environment, "npm_config_cache")
	assert.NotContains(t, dockerDrv.preparedJob.Environment, "PNPM_STORE_DIR")

	// Case 2: job specifies container -> routes to docker driver
	dockerDrv2 := &namedMockDriver{mockDriver: &mockDriver{}, name: "docker"}
	coord2 := NewCoordinator(hostDrv, nil, workDir).
		WithDockerDriver(dockerDrv2).
		WithRepoAlias("aim").
		WithCacheConfig(cacheCfg)

	resp, err = coord2.ExecuteJob(context.Background(), &protocol.JobSpecification{
		JobID:     "job-docker-2",
		Container: &protocol.JobContainer{Image: "golang:1.24"},
		Steps:     []protocol.JobStep{{ID: "s1", Type: "script", Inputs: map[string]string{"script": "echo ok"}}},
	}, "", "")
	require.NoError(t, err)
	require.Equal(t, "success", resp.Conclusion)
	assert.NotContains(t, dockerDrv2.preparedJob.Environment, "GOCACHE")
	assert.NotContains(t, dockerDrv2.preparedJob.Environment, "GOMODCACHE")
	assert.NotContains(t, dockerDrv2.preparedJob.Environment, "CARGO_TARGET_DIR")
	assert.NotContains(t, dockerDrv2.preparedJob.Environment, "npm_config_cache")
	assert.NotContains(t, dockerDrv2.preparedJob.Environment, "PNPM_STORE_DIR")
	_, statErr := os.Stat(filepath.Join(baseDir, "_cache"))
	assert.True(t, os.IsNotExist(statErr))
}

func TestCoordinator_CacheIsolation_WorkflowEnvWins(t *testing.T) {
	baseDir := t.TempDir()
	workDir := filepath.Join(baseDir, "_work")

	var stepSeenEnv map[string]string
	drv := &namedMockDriver{
		name: "host",
		mockDriver: &mockDriver{
			executeFunc: func(_ context.Context, step *driver.StepSpec, _, _ io.Writer) (*driver.StepResult, error) {
				stepSeenEnv = step.Environment
				return &driver.StepResult{ExitCode: 0}, nil
			},
		},
	}

	iso := true
	cacheCfg, err := config.ResolveCacheConfig(baseDir, config.CacheYAMLConfig{Isolate: &iso})
	require.NoError(t, err)

	coord := NewCoordinator(drv, nil, workDir).
		WithRepoAlias("aim").
		WithCacheConfig(cacheCfg)

	job := &protocol.JobSpecification{
		JobID: "job-env-wins",
		Environment: map[string]string{
			"GOCACHE":          "/custom/go-build",
			"npm_config_cache": "/custom/npm",
		},
		Steps: []protocol.JobStep{
			{
				ID:   "s1",
				Type: "script",
				Environment: map[string]string{
					"CARGO_TARGET_DIR": "/step/cargo-target",
					"PNPM_STORE_DIR":   "/step/pnpm-store",
				},
				Inputs: map[string]string{"script": "echo ok"},
			},
		},
	}

	resp, err := coord.ExecuteJob(context.Background(), job, "", "")
	require.NoError(t, err)
	require.Equal(t, "success", resp.Conclusion)

	assert.Equal(t, "/custom/go-build", drv.preparedJob.Environment["GOCACHE"])
	assert.Equal(t, "/custom/npm", drv.preparedJob.Environment["npm_config_cache"])
	assert.Equal(t, filepath.Join(baseDir, "_cache", "global", "go-mod"), drv.preparedJob.Environment["GOMODCACHE"])
	assert.Equal(t, "/step/cargo-target", stepSeenEnv["CARGO_TARGET_DIR"])
	assert.Equal(t, "/step/pnpm-store", stepSeenEnv["PNPM_STORE_DIR"])
	assert.Equal(t, "/custom/go-build", stepSeenEnv["GOCACHE"])
	assert.Equal(t, "/custom/npm", stepSeenEnv["npm_config_cache"])
	_, statErr := os.Stat(filepath.Join(baseDir, "_cache", "global", "go-build"))
	assert.True(t, os.IsNotExist(statErr), "overridden GOCACHE directory should not be created")
	_, npmStatErr := os.Stat(filepath.Join(baseDir, "_cache", "global", "npm"))
	assert.True(t, os.IsNotExist(npmStatErr), "overridden npm_config_cache directory should not be created")
}

func TestCoordinator_CacheIsolation_PerRepoOverrideFalse(t *testing.T) {
	baseDir := t.TempDir()
	workDir := filepath.Join(baseDir, "_work")
	drv := &namedMockDriver{mockDriver: &mockDriver{}, name: "host"}

	tTrue, tFalse := true, false
	global := config.CacheYAMLConfig{Isolate: &tTrue}
	repo := config.CacheYAMLConfig{Isolate: &tFalse}

	resolved, err := config.ResolveRepoCacheConfig(baseDir, global, repo)
	require.NoError(t, err)
	assert.False(t, resolved.Isolate)

	coord := NewCoordinator(drv, nil, workDir).
		WithRepoAlias("aim").
		WithCacheConfig(resolved)

	resp, err := coord.ExecuteJob(context.Background(), &protocol.JobSpecification{
		JobID: "job-repo-off",
		Steps: []protocol.JobStep{{ID: "s1", Type: "script", Inputs: map[string]string{"script": "echo ok"}}},
	}, "", "")
	require.NoError(t, err)
	require.Equal(t, "success", resp.Conclusion)

	assert.NotContains(t, drv.preparedJob.Environment, "GOCACHE")
	assert.NotContains(t, drv.preparedJob.Environment, "GOMODCACHE")
	assert.NotContains(t, drv.preparedJob.Environment, "CARGO_TARGET_DIR")
	assert.NotContains(t, drv.preparedJob.Environment, "npm_config_cache")
	assert.NotContains(t, drv.preparedJob.Environment, "PNPM_STORE_DIR")
}
