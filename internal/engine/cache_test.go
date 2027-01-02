package engine

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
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

func isolatedCaches(baseDir string) func() (config.ResolvedCacheConfig, error) {
	return func() (config.ResolvedCacheConfig, error) {
		return config.ResolveCacheConfig(baseDir, config.CacheYAMLConfig{Isolate: true})
	}
}

// isolateHostCaches keeps a test away from the caches of this computer.
func isolateHostCaches(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	for _, name := range []string{"PNPM_HOME", "GOCACHE", "GOMODCACHE", "npm_config_cache",
		"npm_config_store_dir", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(name, "")
	}
}

func TestCoordinator_CacheIsolation_DefaultOff(t *testing.T) {
	isolateHostCaches(t)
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
	assert.NotContains(t, drv.preparedJob.Environment, "npm_config_cache")
	assert.NotContains(t, drv.preparedJob.Environment, "npm_config_store_dir")
	assert.NotContains(t, drv.preparedJob.Environment, "pnpm_config_store_dir")
	_, statErr := os.Stat(cacheDir)
	assert.True(t, os.IsNotExist(statErr))
}

func TestCoordinator_CacheIsolation_HostDriverInjectsAndCreates0700(t *testing.T) {
	isolateHostCaches(t)
	baseDir := t.TempDir()
	workDir := filepath.Join(baseDir, "_work")
	drv := &namedMockDriver{mockDriver: &mockDriver{}, name: "host"}

	cacheCfg := isolatedCaches(baseDir)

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
	expectedNPM := filepath.Join(baseDir, "_cache", "global", "npm")
	expectedPNPM := filepath.Join(baseDir, "_cache", "global", "pnpm")

	assert.Equal(t, expectedGoBuild, drv.preparedJob.Environment["GOCACHE"])
	assert.Equal(t, expectedGoMod, drv.preparedJob.Environment["GOMODCACHE"])
	assert.Equal(t, expectedNPM, drv.preparedJob.Environment["npm_config_cache"])
	assert.Equal(t, expectedPNPM, drv.preparedJob.Environment["npm_config_store_dir"])
	assert.Equal(t, expectedPNPM, drv.preparedJob.Environment["pnpm_config_store_dir"])
	assert.NotContains(t, drv.preparedJob.Environment, "PNPM_STORE_DIR")

	for _, dir := range []string{expectedGoBuild, expectedGoMod, expectedNPM, expectedPNPM} {
		info, err := os.Stat(dir)
		require.NoError(t, err)
		assert.True(t, info.IsDir())
		assert.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	}
}

func TestCoordinator_CacheIsolation_DockerDriverSkips(t *testing.T) {
	isolateHostCaches(t)
	baseDir := t.TempDir()
	workDir := filepath.Join(baseDir, "_work")
	hostDrv := &namedMockDriver{mockDriver: &mockDriver{}, name: "host"}
	dockerDrv := &namedMockDriver{mockDriver: &mockDriver{}, name: "docker"}

	cacheCfg := isolatedCaches(baseDir)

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
	assert.NotContains(t, dockerDrv.preparedJob.Environment, "npm_config_cache")
	assert.NotContains(t, dockerDrv.preparedJob.Environment, "npm_config_store_dir")
	assert.NotContains(t, dockerDrv.preparedJob.Environment, "pnpm_config_store_dir")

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
	assert.NotContains(t, dockerDrv2.preparedJob.Environment, "npm_config_cache")
	assert.NotContains(t, dockerDrv2.preparedJob.Environment, "npm_config_store_dir")
	assert.NotContains(t, dockerDrv2.preparedJob.Environment, "pnpm_config_store_dir")
	_, statErr := os.Stat(filepath.Join(baseDir, "_cache"))
	assert.True(t, os.IsNotExist(statErr))
}

func TestCoordinator_CacheIsolation_WorkflowEnvWins(t *testing.T) {
	isolateHostCaches(t)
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

	cacheCfg := isolatedCaches(baseDir)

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
					"npm_config_store_dir": "/step/pnpm-store",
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
	assert.Equal(t, "/step/pnpm-store", stepSeenEnv["npm_config_store_dir"])
	assert.Equal(t, "/custom/go-build", stepSeenEnv["GOCACHE"])
	assert.Equal(t, "/custom/npm", stepSeenEnv["npm_config_cache"])
	_, statErr := os.Stat(filepath.Join(baseDir, "_cache", "global", "go-build"))
	assert.True(t, os.IsNotExist(statErr), "overridden GOCACHE directory should not be created")
	_, npmStatErr := os.Stat(filepath.Join(baseDir, "_cache", "global", "npm"))
	assert.True(t, os.IsNotExist(npmStatErr), "overridden npm_config_cache directory should not be created")
}

func TestCoordinator_CacheIsolation_AnyVariableOfAKindWins(t *testing.T) {
	cacheVars := []string{"GOCACHE", "GOMODCACHE", "npm_config_cache", "npm_config_store_dir", "pnpm_config_store_dir"}
	tests := []struct {
		name    string
		set     string
		kind    string
		skipped []string
	}{
		{"go build in lower case", "gocache", config.CacheKindGoBuild, []string{"GOCACHE"}},
		{"npm in upper case", "NPM_CONFIG_CACHE", config.CacheKindNPM, []string{"npm_config_cache"}},
		{"pnpm 10 name", "npm_config_store_dir", config.CacheKindPNPM, []string{"npm_config_store_dir", "pnpm_config_store_dir"}},
		{"pnpm 11 name", "pnpm_config_store_dir", config.CacheKindPNPM, []string{"npm_config_store_dir", "pnpm_config_store_dir"}},
		{"pnpm 10 name in upper case", "NPM_CONFIG_STORE_DIR", config.CacheKindPNPM, []string{"npm_config_store_dir", "pnpm_config_store_dir"}},
		{"pnpm 11 name in upper case", "PNPM_CONFIG_STORE_DIR", config.CacheKindPNPM, []string{"npm_config_store_dir", "pnpm_config_store_dir"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			isolateHostCaches(t)
			baseDir := t.TempDir()
			drv := &namedMockDriver{mockDriver: &mockDriver{}, name: "host"}
			coord := NewCoordinator(drv, nil, filepath.Join(baseDir, "_work")).
				WithCacheConfig(isolatedCaches(baseDir))

			resp, err := coord.ExecuteJob(context.Background(), &protocol.JobSpecification{
				JobID:       "job-wins",
				Environment: map[string]string{tt.set: "/custom"},
				Steps:       []protocol.JobStep{{ID: "s1", Type: "script", Inputs: map[string]string{"script": "echo ok"}}},
			}, "", "")
			require.NoError(t, err)
			require.Equal(t, "success", resp.Conclusion)

			env := drv.preparedJob.Environment
			assert.Equal(t, "/custom", env[tt.set])
			for _, name := range cacheVars {
				switch {
				case name == tt.set:
				case slices.Contains(tt.skipped, name):
					assert.NotContains(t, env, name)
				default:
					assert.Contains(t, env, name)
				}
			}
			assert.NoDirExists(t, filepath.Join(baseDir, "_cache", "global", tt.kind))
		})
	}
}

func TestCoordinator_CacheIsolation_FolderNotCreatableSkipsOnlyThatKind(t *testing.T) {
	isolateHostCaches(t)
	baseDir := t.TempDir()
	global := filepath.Join(baseDir, "_cache", "global")
	require.NoError(t, os.MkdirAll(global, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(global, "go-mod"), nil, 0o600))
	drv := &namedMockDriver{mockDriver: &mockDriver{}, name: "host"}
	coord := NewCoordinator(drv, nil, filepath.Join(baseDir, "_work")).
		WithCacheConfig(isolatedCaches(baseDir))

	resp, err := coord.ExecuteJob(context.Background(), &protocol.JobSpecification{
		JobID: "job-blocked",
		Steps: []protocol.JobStep{{ID: "s1", Type: "script", Inputs: map[string]string{"script": "echo ok"}}},
	}, "", "")
	require.NoError(t, err)
	require.Equal(t, "success", resp.Conclusion)

	env := drv.preparedJob.Environment
	assert.NotContains(t, env, "GOMODCACHE")
	assert.Equal(t, filepath.Join(global, "go-build"), env["GOCACHE"])
	assert.Equal(t, filepath.Join(global, "npm"), env["npm_config_cache"])
	assert.Equal(t, filepath.Join(global, "pnpm"), env["pnpm_config_store_dir"])
}

func TestCoordinator_CacheIsolation_SettingsReadAtEachJobStart(t *testing.T) {
	isolateHostCaches(t)
	baseDir := t.TempDir()
	drv := &namedMockDriver{mockDriver: &mockDriver{}, name: "host"}
	var current config.CacheYAMLConfig
	var loadErr error
	coord := NewCoordinator(drv, nil, filepath.Join(baseDir, "_work")).
		WithCacheConfig(func() (config.ResolvedCacheConfig, error) {
			if loadErr != nil {
				return config.ResolvedCacheConfig{}, loadErr
			}
			return config.ResolveCacheConfig(baseDir, current)
		})

	run := func(id string) map[string]string {
		resp, err := coord.ExecuteJob(context.Background(), &protocol.JobSpecification{
			JobID: id,
			Steps: []protocol.JobStep{{ID: "s1", Type: "script", Inputs: map[string]string{"script": "echo ok"}}},
		}, "", "")
		require.NoError(t, err)
		require.Equal(t, "success", resp.Conclusion)
		return drv.preparedJob.Environment
	}

	assert.NotContains(t, run("job-off"), "GOCACHE")
	current.Isolate = true
	assert.Equal(t, filepath.Join(baseDir, "_cache", "global", "go-build"), run("job-on")["GOCACHE"])
	loadErr = errors.New("broken config file")
	assert.NotContains(t, run("job-broken"), "GOCACHE")
}
