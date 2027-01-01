package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadSupervisorConfig_Valid(t *testing.T) {
	yamlContent := `version: "1"
global:
  max_concurrent_jobs: 2
  default_driver: host
  retention:
    max_runs: 50
    max_disk_mb: 500
  docker:
    socket: "/var/run/docker.sock"
    auto_pull: true

repos:
  aim:
    url: https://github.com/adrijshikhar/aim
    config_dir: repos/aim
    max_concurrent_jobs: 1
    driver: host
    limits:
      cpu: "4.0"
      memory: "8GB"
      timeout: "25m"
      pids: 512
  cxstatusline:
    url: https://github.com/adrijshikhar/cxstatusline
    max_concurrent_jobs: 1
    limits:
      cpu: 2
      memory: "3GiB"
      timeout: "15m"
`
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.yaml")
	err := os.WriteFile(cfgPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	cfg, err := LoadSupervisorConfig(cfgPath)
	require.NoError(t, err)
	require.NotNil(t, cfg)

	assert.Equal(t, "1", cfg.Version)
	assert.Equal(t, 2, cfg.Global.MaxConcurrentJobs)
	assert.Equal(t, "host", cfg.Global.DefaultDriver)
	assert.Equal(t, 50, cfg.Global.Retention.MaxRuns)
	assert.Equal(t, int64(500), cfg.Global.Retention.MaxDiskMB)
	assert.Equal(t, "/var/run/docker.sock", cfg.Global.Docker.Socket)
	assert.True(t, cfg.Global.Docker.AutoPull != nil && *cfg.Global.Docker.AutoPull)
	require.Len(t, cfg.Repos, 2)

	aimRepo := cfg.Repos["aim"]
	assert.Equal(t, "https://github.com/adrijshikhar/aim", aimRepo.URL)
	expectedAimDir := filepath.Join(tmpDir, "repos", "aim")
	assert.Equal(t, expectedAimDir, aimRepo.ConfigDir)
	assert.Equal(t, 1, aimRepo.MaxConcurrentJobs)
	assert.Equal(t, "host", aimRepo.Driver)

	aimLimits, err := aimRepo.ParseLimits()
	require.NoError(t, err)
	assert.Equal(t, 4.0, aimLimits.CPU)
	assert.Equal(t, int64(8000000000), aimLimits.Memory)
	assert.Equal(t, 25*time.Minute, aimLimits.Timeout)
	assert.Equal(t, int64(512), aimLimits.Pids)

	cxRepo := cfg.Repos["cxstatusline"]
	assert.Equal(t, "https://github.com/adrijshikhar/cxstatusline", cxRepo.URL)
	expectedCxDir := filepath.Join(tmpDir, "repos", "cxstatusline")
	assert.Equal(t, expectedCxDir, cxRepo.ConfigDir)
	assert.Equal(t, 1, cxRepo.MaxConcurrentJobs)

	cxLimits, err := cxRepo.ParseLimits()
	require.NoError(t, err)
	assert.Equal(t, 2.0, cxLimits.CPU)
	assert.Equal(t, int64(3*1024*1024*1024), cxLimits.Memory)
	assert.Equal(t, 15*time.Minute, cxLimits.Timeout)
}

func TestLoadSupervisorConfig_Defaults(t *testing.T) {
	yamlContent := `version: "1"
repos:
  minimal:
    url: https://github.com/example/minimal
  abs_dir:
    url: https://github.com/example/abs
    config_dir: /custom/absolute/path
`
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.yaml")
	err := os.WriteFile(cfgPath, []byte(yamlContent), 0644)
	require.NoError(t, err)

	cfg, err := LoadSupervisorConfig(cfgPath)
	require.NoError(t, err)

	// Global default
	assert.Equal(t, 2, cfg.Global.MaxConcurrentJobs)

	// Minimal repo defaults
	minimal := cfg.Repos["minimal"]
	assert.Equal(t, 1, minimal.MaxConcurrentJobs)
	assert.Equal(t, filepath.Join(tmpDir, "repos", "minimal"), minimal.ConfigDir)
	limits, err := minimal.ParseLimits()
	require.NoError(t, err)
	assert.Equal(t, float64(0), limits.CPU)
	assert.Equal(t, int64(0), limits.Memory)
	assert.Equal(t, int64(0), limits.Pids)
	assert.Equal(t, time.Duration(0), limits.Timeout)

	// Absolute config_dir remains unchanged
	absRepo := cfg.Repos["abs_dir"]
	assert.Equal(t, "/custom/absolute/path", absRepo.ConfigDir)
}

func TestLoadSupervisorConfig_ValidationErrors(t *testing.T) {
	tests := []struct {
		name    string
		content string
	}{
		{"missing version", `global: {max_concurrent_jobs: 2}`},
		{"wrong version", `version: "2"` + "\n" + `global: {max_concurrent_jobs: 2}` + "\n" + `repos: {a: {url: "http"}}`},
		{"empty repos", `version: "1"` + "\n" + `global: {max_concurrent_jobs: 2}` + "\n" + `repos: {}`},
		{"missing repos key", `version: "1"` + "\n" + `global: {max_concurrent_jobs: 2}`},
		{"negative timeout", `version: "1"` + "\n" + `global: {max_concurrent_jobs: 1}` + "\n" + `repos: {a: {url: "http", limits: {timeout: "-5m"}}}`},
		{"invalid timeout format", `version: "1"` + "\n" + `repos: {a: {url: "http", limits: {timeout: "invalid"}}}`},
		{"negative pids", `version: "1"` + "\n" + `repos: {a: {url: "http", limits: {pids: -1}}}`},
		{"invalid cpu", `version: "1"` + "\n" + `repos: {a: {url: "http", limits: {cpu: "invalid"}}}`},
		{"negative cpu", `version: "1"` + "\n" + `repos: {a: {url: "http", limits: {cpu: -2}}}`},
		{"invalid memory", `version: "1"` + "\n" + `repos: {a: {url: "http", limits: {memory: "not_a_size"}}}`},
		{"negative memory", `version: "1"` + "\n" + `repos: {a: {url: "http", limits: {memory: "-10MB"}}}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			cfgPath := filepath.Join(tmpDir, "config.yaml")
			err := os.WriteFile(cfgPath, []byte(tc.content), 0644)
			require.NoError(t, err)

			_, err = LoadSupervisorConfig(cfgPath)
			assert.Error(t, err, "expected error for case: %s", tc.name)
		})
	}

	t.Run("non-existent file", func(t *testing.T) {
		_, err := LoadSupervisorConfig("/non/existent/path/config.yaml")
		assert.Error(t, err)
	})

	t.Run("corrupted yaml", func(t *testing.T) {
		tmpDir := t.TempDir()
		cfgPath := filepath.Join(tmpDir, "config.yaml")
		_ = os.WriteFile(cfgPath, []byte("{not valid yaml: ["), 0644)
		_, err := LoadSupervisorConfig(cfgPath)
		assert.Error(t, err)
	})
}

func TestIsMultiRepoConfig(t *testing.T) {
	tmpDir := t.TempDir()

	// Valid multi-repo config
	validPath := filepath.Join(tmpDir, "valid.yaml")
	err := os.WriteFile(validPath, []byte(`version: "1"`+"\n"+`repos:`+"\n"+`  repo1:`+"\n"+`    url: http`), 0644)
	require.NoError(t, err)
	assert.True(t, IsMultiRepoConfig(validPath))

	// Single-runner config (no version: "1" and no repos)
	singleRunnerPath := filepath.Join(tmpDir, "single.yaml")
	err = os.WriteFile(singleRunnerPath, []byte(`runner:`+"\n"+`  name: test-runner`+"\n"+`  work_folder: _work`), 0644)
	require.NoError(t, err)
	assert.False(t, IsMultiRepoConfig(singleRunnerPath))

	// Version not "1"
	wrongVersionPath := filepath.Join(tmpDir, "wrong_ver.yaml")
	err = os.WriteFile(wrongVersionPath, []byte(`version: "2"`+"\n"+`repos:`+"\n"+`  repo1:`+"\n"+`    url: http`), 0644)
	require.NoError(t, err)
	assert.False(t, IsMultiRepoConfig(wrongVersionPath))

	// Empty repos
	emptyReposPath := filepath.Join(tmpDir, "empty_repos.yaml")
	err = os.WriteFile(emptyReposPath, []byte(`version: "1"`+"\n"+`repos: {}`), 0644)
	require.NoError(t, err)
	assert.False(t, IsMultiRepoConfig(emptyReposPath))

	// Non-existent file
	assert.False(t, IsMultiRepoConfig(filepath.Join(tmpDir, "does_not_exist.yaml")))

	// Corrupted yaml
	badYamlPath := filepath.Join(tmpDir, "bad.yaml")
	err = os.WriteFile(badYamlPath, []byte("{ bad yaml: ["), 0644)
	require.NoError(t, err)
	assert.False(t, IsMultiRepoConfig(badYamlPath))
}

func TestRepoConfig_ParseLimits_EdgeCases(t *testing.T) {
	var nilRepo *RepoConfig
	lim, err := nilRepo.ParseLimits()
	assert.NoError(t, err)
	assert.Nil(t, lim)

	repo := &RepoConfig{
		Limits: LimitsYAMLConfig{
			CPU: "500m",
		},
	}
	lim, err = repo.ParseLimits()
	require.NoError(t, err)
	assert.Equal(t, 0.5, lim.CPU)

	repoFloat := &RepoConfig{
		Limits: LimitsYAMLConfig{
			CPU: 1.5,
		},
	}
	limFloat, err := repoFloat.ParseLimits()
	require.NoError(t, err)
	assert.Equal(t, 1.5, limFloat.CPU)
}

func TestLoadSupervisorConfig_RejectsUnsafeAliasTraversal(t *testing.T) {
	unsafeAliases := []string{
		"../../evil",
		"foo/bar",
		`foo\bar`,
		"..",
		".hidden",
		"-leading-dash",
		"repo..name",
		"bad alias!",
		"",
	}

	for _, alias := range unsafeAliases {
		t.Run("alias_"+alias, func(t *testing.T) {
			dir := t.TempDir()
			cfgPath := filepath.Join(dir, "config.yaml")
			content := "version: '1'\nrepos:\n  '" + alias + "':\n    url: https://github.com/a/b\n"
			require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))
			_, err := LoadSupervisorConfig(cfgPath)
			require.Error(t, err, "expected alias %q to be rejected", alias)
		})
	}
}

func TestLoadSupervisorConfig_RejectsEscapingRelativeConfigDir(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	content := "version: '1'\nrepos:\n  good:\n    url: https://github.com/a/b\n    config_dir: '../../evil'\n"
	require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))
	_, err := LoadSupervisorConfig(cfgPath)
	require.Error(t, err)
}

func TestSaveSupervisorConfig_Permissions0600(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.yaml")
	cfg := &SupervisorConfig{
		Version: "1",
		Global:  GlobalConfig{MaxConcurrentJobs: 2},
		Repos: map[string]RepoConfig{
			"aim": {URL: "https://github.com/a/b"},
		},
	}
	require.NoError(t, SaveSupervisorConfig(cfgPath, cfg))

	info, err := os.Stat(cfgPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
}

func TestVerifyDirContained_SymlinkWithMissingLeaf(t *testing.T) {
	baseDir := t.TempDir()
	outsideDir := t.TempDir()

	// Symlink to existing outside dir, with non-existent leaf appended
	escapeLink := filepath.Join(baseDir, "escape")
	require.NoError(t, os.Symlink(outsideDir, escapeLink))
	err := verifyDirContained(baseDir, filepath.Join(escapeLink, "missing", "leaf"))
	require.Error(t, err)

	// Dangling symlink pointing outside base dir
	danglingLink := filepath.Join(baseDir, "dangling")
	require.NoError(t, os.Symlink(filepath.Join(outsideDir, "nonexistent"), danglingLink))
	err = verifyDirContained(baseDir, filepath.Join(danglingLink, "leaf"))
	require.Error(t, err)

	// Valid non-existent nested dir under base dir
	err = verifyDirContained(baseDir, filepath.Join(baseDir, "repos", "new-repo", "sub"))
	require.NoError(t, err)
}

func TestVerifyDirContained_DanglingSymlinkDotDotBypass(t *testing.T) {
	baseDir := t.TempDir()
	outsideDir := t.TempDir()
	evalBase, err := filepath.EvalSymlinks(baseDir)
	require.NoError(t, err)

	// Exact Codex repro:
	//   base/pivot -> /outside/sub
	//   base/cfg   -> pivot/../future
	// with /outside/future initially missing.
	outsideSub := filepath.Join(outsideDir, "sub")
	require.NoError(t, os.MkdirAll(outsideSub, 0o700))
	require.NoError(t, os.Symlink(outsideSub, filepath.Join(baseDir, "pivot")))
	sep := string(filepath.Separator)
	require.NoError(t, os.Symlink("pivot"+sep+".."+sep+"future", filepath.Join(baseDir, "cfg")))

	err = verifyDirContained(baseDir, filepath.Join(baseDir, "cfg"))
	require.Error(t, err, "cfg -> pivot/../future must be rejected when pivot escapes base")

	// Also reject direct uncleaned traversal through pivot in verifyDirContained and YAML config_dir.
	rawTarget := baseDir + sep + "pivot" + sep + ".." + sep + "future"
	err = verifyDirContained(baseDir, rawTarget)
	require.Error(t, err)

	cfgPath := filepath.Join(baseDir, "config.yaml")
	cfgYAML := "version: '1'\nrepos:\n  evil:\n    url: https://github.com/a/b\n    config_dir: pivot/../future\n"
	require.NoError(t, os.WriteFile(cfgPath, []byte(cfgYAML), 0o600))
	_, err = LoadSupervisorConfig(cfgPath)
	require.Error(t, err)

	// Same bypass when pivot target itself (/outside/missing-sub) does not exist yet.
	require.NoError(t, os.Symlink(filepath.Join(outsideDir, "missing-sub"), filepath.Join(baseDir, "pivot-dangling")))
	require.NoError(t, os.Symlink("pivot-dangling"+sep+".."+sep+"future", filepath.Join(baseDir, "cfg-dangling")))
	err = verifyDirContained(baseDir, filepath.Join(baseDir, "cfg-dangling"))
	require.Error(t, err)

	// Missing directory followed by .. back to an escaping symlink.
	err = verifyDirContained(baseDir, baseDir+sep+"missing"+sep+".."+sep+"pivot")
	require.Error(t, err)

	// Nested relative .. chain through an escaping symlink.
	d1 := filepath.Join(baseDir, "d1")
	require.NoError(t, os.MkdirAll(d1, 0o700))
	require.NoError(t, os.Symlink(filepath.Join(outsideDir, "x", "y"), filepath.Join(d1, "d2")))
	require.NoError(t, os.Symlink("d1"+sep+"d2"+sep+".."+sep+".."+sep+"future", filepath.Join(baseDir, "nested-escape")))
	err = verifyDirContained(baseDir, filepath.Join(baseDir, "nested-escape"))
	require.Error(t, err)

	// Valid internal dangling relative symlink.
	require.NoError(t, os.MkdirAll(filepath.Join(baseDir, "repos"), 0o700))
	require.NoError(t, os.Symlink(filepath.Join("repos", "future-repo"), filepath.Join(baseDir, "internal-rel")))
	require.NoError(t, verifyDirContained(baseDir, filepath.Join(baseDir, "internal-rel")))

	// Valid internal dangling absolute symlink.
	require.NoError(t, os.Symlink(filepath.Join(evalBase, "repos", "future-abs"), filepath.Join(baseDir, "internal-abs")))
	require.NoError(t, verifyDirContained(baseDir, filepath.Join(baseDir, "internal-abs")))

	// Valid internal relative .. chain.
	ab := filepath.Join(baseDir, "a", "b")
	require.NoError(t, os.MkdirAll(ab, 0o700))
	require.NoError(t, os.Symlink(filepath.Join("..", "c", "future"), filepath.Join(ab, "link")))
	require.NoError(t, verifyDirContained(baseDir, filepath.Join(ab, "link")))

	// Mutual symlink loop (>40 hops).
	require.NoError(t, os.Symlink("loop-b", filepath.Join(baseDir, "loop-a")))
	require.NoError(t, os.Symlink("loop-a", filepath.Join(baseDir, "loop-b")))
	err = verifyDirContained(baseDir, filepath.Join(baseDir, "loop-a"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "too many symlink hops")

	// Self-referencing symlink loop (>40 hops).
	require.NoError(t, os.Symlink("self-loop", filepath.Join(baseDir, "self-loop")))
	err = verifyDirContained(baseDir, filepath.Join(baseDir, "self-loop"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "too many symlink hops")
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.json")
	require.NoError(t, WriteFileAtomic(path, []byte(`{"ok":true}`), 0o600))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, `{"ok":true}`, string(data))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestLoadWebYAMLConfig(t *testing.T) {
	t.Run("missing file returns zero config without error", func(t *testing.T) {
		dir := t.TempDir()
		cfg, err := LoadWebYAMLConfig(dir)
		require.NoError(t, err)
		assert.Equal(t, WebYAMLConfig{}, cfg)
	})

	t.Run("loads config.yml fallback when config.yaml missing", func(t *testing.T) {
		dir := t.TempDir()
		content := "version: '1'\nglobal:\n  web:\n    host: 0.0.0.0\n    port: 19000\n    secure_cookie: false\n    no_open: true\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yml"), []byte(content), 0o600))

		cfg, err := LoadWebYAMLConfig(dir)
		require.NoError(t, err)
		assert.Equal(t, "0.0.0.0", cfg.Host)
		require.NotNil(t, cfg.Port)
		assert.Equal(t, 19000, *cfg.Port)
		require.NotNil(t, cfg.SecureCookie)
		assert.False(t, *cfg.SecureCookie)
		require.NotNil(t, cfg.NoOpen)
		assert.True(t, *cfg.NoOpen)
	})

	t.Run("loads port 0 explicitly", func(t *testing.T) {
		dir := t.TempDir()
		content := "version: '1'\nglobal:\n  web:\n    port: 0\n"
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600))

		cfg, err := LoadWebYAMLConfig(dir)
		require.NoError(t, err)
		require.NotNil(t, cfg.Port)
		assert.Equal(t, 0, *cfg.Port)
		require.NoError(t, cfg.Validate())
	})

	t.Run("validate checks port bounds", func(t *testing.T) {
		pNeg := -1
		pHigh := 70000
		pMax := 65535
		require.NoError(t, (WebYAMLConfig{}).Validate())
		require.NoError(t, (WebYAMLConfig{Port: &pMax}).Validate())
		require.Error(t, (WebYAMLConfig{Port: &pNeg}).Validate())
		require.Error(t, (WebYAMLConfig{Port: &pHigh}).Validate())
	})

	t.Run("malformed YAML returns error mentioning filename", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("{invalid: ["), 0o600))
		// Even if config.yml is valid, malformed config.yaml must fail rather than fall through.
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yml"), []byte("version: '1'\n"), 0o600))

		_, err := LoadWebYAMLConfig(dir)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "config.yaml")
	})

	t.Run("unreadable config path returns error mentioning filename", func(t *testing.T) {
		dir := t.TempDir()
		// A directory named config.yaml fails os.ReadFile with EISDIR (not os.ErrNotExist).
		require.NoError(t, os.Mkdir(filepath.Join(dir, "config.yaml"), 0o700))

		_, err := LoadWebYAMLConfig(dir)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "config.yaml")
	})
}
