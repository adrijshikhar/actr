package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

func TestWebYAMLWinsOverConfigYAML(t *testing.T) {
	dir := t.TempDir()
	configYAML := "version: '1'\nglobal:\n  web:\n    host: 0.0.0.0\n    port: 19000\n    auth_token: old\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(configYAML), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, WebConfigFile), []byte("port: 19001\n"), 0o600))

	cfg, err := LoadWebYAMLConfig(dir)
	require.NoError(t, err)
	require.NotNil(t, cfg.Port)
	assert.Equal(t, 19001, *cfg.Port)
	assert.Equal(t, "", cfg.Host)
	assert.Equal(t, "", cfg.AuthToken)
}

func TestSaveWebConfigCarriesOldValuesAndLeavesConfigYAML(t *testing.T) {
	dir := t.TempDir()
	configBytes := []byte("version: '1'\nglobal:\n  web:\n    auth_token: old\n")
	configPath := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(configPath, configBytes, 0o600))

	cfg, err := LoadWebYAMLConfig(dir)
	require.NoError(t, err)
	cfg.Name = "box"

	require.NoError(t, SaveWebConfig(dir, cfg))

	info, err := os.Stat(filepath.Join(dir, WebConfigFile))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	// Also verify SaveWebConfig creates a missing directory with mode 0700.
	newDir := filepath.Join(t.TempDir(), "fresh")
	require.NoError(t, SaveWebConfig(newDir, cfg))
	dirInfo, err := os.Stat(newDir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())

	reloaded, err := LoadWebYAMLConfig(dir)
	require.NoError(t, err)
	assert.Equal(t, "old", reloaded.AuthToken)
	assert.Equal(t, "box", reloaded.Name)

	gotConfigBytes, err := os.ReadFile(configPath)
	require.NoError(t, err)
	assert.Equal(t, configBytes, gotConfigBytes)
}

func TestValidateName(t *testing.T) {
	for _, valid := range []string{"a", "home-server", strings.Repeat("a", 40)} {
		assert.NoError(t, ValidateName(valid), "name %q", valid)
	}
	for _, invalid := range []string{"", "-a", "a-", "A", "a b", "(setting)", strings.Repeat("a", 41)} {
		assert.Error(t, ValidateName(invalid), "name %q", invalid)
	}
}

func TestNameFromHost(t *testing.T) {
	assert.Equal(t, "my-mac", NameFromHost("My-Mac.local"))
	assert.Equal(t, "actr", NameFromHost("..."))
}

func TestValidatePublicURL(t *testing.T) {
	require.NoError(t, (WebYAMLConfig{PublicURL: "https://a.example:8443"}).Validate())
	for _, bad := range []string{
		"http://a.example",
		"https://u@a.example",
		"https://a.example/x",
		"https://a.example?q=1",
		"https://a.example#frag",
	} {
		assert.Error(t, (WebYAMLConfig{PublicURL: bad}).Validate(), "public_url %q", bad)
	}
}

func TestConfigYAMLWebSectionIsCheckedOnlyWhenUsed(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	content := "version: '1'\nglobal:\n  web:\n    name: Old_Name\nrepos:\n  a:\n    url: https://github.com/o/r\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	_, loadErr := LoadWebYAMLConfig(dir)
	_, supErr := LoadSupervisorConfig(path)
	for _, err := range []error{loadErr, supErr} {
		require.Error(t, err)
		assert.Contains(t, err.Error(), path)
		assert.Contains(t, err.Error(), "name")
	}

	require.NoError(t, os.WriteFile(filepath.Join(dir, WebConfigFile), []byte("name: box\n"), 0o600))
	_, err := LoadSupervisorConfig(path)
	require.NoError(t, err)
}
