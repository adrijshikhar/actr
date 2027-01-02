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

	t.Run("reads web.yaml and nothing else", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("global:\n  web:\n    host: 0.0.0.0\n"), 0o600))
		cfg, err := LoadWebYAMLConfig(dir)
		require.NoError(t, err)
		assert.Equal(t, WebYAMLConfig{}, cfg)

		require.NoError(t, os.WriteFile(filepath.Join(dir, WebConfigFile), []byte("port: 0\n"), 0o600))
		cfg, err = LoadWebYAMLConfig(dir)
		require.NoError(t, err)
		require.NotNil(t, cfg.Port)
		assert.Equal(t, 0, *cfg.Port)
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
		require.NoError(t, os.WriteFile(filepath.Join(dir, WebConfigFile), []byte("{invalid: ["), 0o600))

		_, err := LoadWebYAMLConfig(dir)
		require.ErrorContains(t, err, WebConfigFile)
	})

	t.Run("unreadable config path returns error mentioning filename", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(dir, WebConfigFile), 0o700))

		_, err := LoadWebYAMLConfig(dir)
		require.ErrorContains(t, err, WebConfigFile)
	})
}

func TestSaveWebConfig(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fresh")
	require.NoError(t, SaveWebConfig(dir, WebYAMLConfig{Name: "box"}))

	info, err := os.Stat(filepath.Join(dir, WebConfigFile))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	dirInfo, err := os.Stat(dir)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), dirInfo.Mode().Perm())

	reloaded, err := LoadWebYAMLConfig(dir)
	require.NoError(t, err)
	assert.Equal(t, "box", reloaded.Name)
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
