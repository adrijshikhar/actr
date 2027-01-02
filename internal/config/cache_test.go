package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var allKinds = []string{CacheKindGoBuild, CacheKindGoMod, CacheKindNPM, CacheKindPNPM}

func TestResolveCacheConfig(t *testing.T) {
	baseDir := t.TempDir()

	off, err := ResolveCacheConfig(baseDir, CacheYAMLConfig{})
	require.NoError(t, err)
	assert.False(t, off.Isolate)
	assert.False(t, off.HasLimit())
	assert.Equal(t, filepath.Join(baseDir, "_cache"), off.Dir)
	assert.Equal(t, allKinds, off.Include)

	on, err := ResolveCacheConfig(baseDir, CacheYAMLConfig{
		Isolate: true, Dir: "custom-cache", MaxAgeDays: 3650, Include: []string{" npm", "npm"},
	})
	require.NoError(t, err)
	assert.True(t, on.Isolate)
	assert.True(t, on.HasLimit())
	assert.Equal(t, []string{CacheKindNPM}, on.Include)
	assert.True(t, on.HasKind(CacheKindNPM))
	assert.False(t, on.HasKind(CacheKindPNPM))
	assert.Equal(t, filepath.Join(baseDir, "custom-cache", "global", "pnpm"), on.KindDir(CacheKindPNPM))

	for _, c := range []CacheYAMLConfig{{MaxDiskMB: 1}, {MaxAgeDays: 1}, {MinFreeGB: 1}} {
		r, err := ResolveCacheConfig(baseDir, c)
		require.NoError(t, err)
		assert.True(t, r.HasLimit(), "%+v", c)
	}
}

func TestCacheConfig_ValidationRejectsInvalidValuesAndTraversal(t *testing.T) {
	baseDir := t.TempDir()
	outside := t.TempDir()
	require.NoError(t, os.Symlink(outside, filepath.Join(baseDir, "escape-link")))

	cases := map[string]CacheYAMLConfig{
		"relative traversal":    {Dir: "../outside"},
		"nested traversal":      {Dir: "sub/../../outside"},
		"dot dir equals base":   {Dir: "."},
		"absolute equals base":  {Dir: baseDir},
		"filesystem root":       {Dir: "/"},
		"symlink escape":        {Dir: "escape-link/cache"},
		"negative max_disk_mb":  {MaxDiskMB: -1},
		"negative max_age_days": {MaxAgeDays: -5},
		"huge max_age_days":     {MaxAgeDays: 3651},
		"negative min_free_gb":  {MinFreeGB: -2},
		"cargo is no kind":      {Include: []string{"cargo"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Error(t, c.Validate(baseDir))
		})
	}

	for _, dir := range []string{"~", "~/cache", " ~user/cache"} {
		assert.ErrorContains(t, CacheYAMLConfig{Dir: dir}.Validate(baseDir), "full path", dir)
	}
}

func TestLoadCacheConfig(t *testing.T) {
	tests := map[string]string{
		"one repository":    "cache:\n  isolate: true\n  min_free_gb: 20\n",
		"several":           "version: \"1\"\nglobal:\n  cache:\n    isolate: true\n    min_free_gb: 20\nrepos:\n  aim:\n    url: https://github.com/example/aim\n",
		"no file means off": "",
	}
	for name, content := range tests {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if content != "" {
				require.NoError(t, os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o600))
			}
			got, err := LoadCacheConfig(dir)
			require.NoError(t, err)
			assert.Equal(t, content != "", got.Isolate)
			assert.Equal(t, content != "", got.HasLimit())
			assert.Equal(t, filepath.Join(dir, "_cache"), got.Dir)
			assert.Equal(t, allKinds, got.Include)
		})
	}
}
