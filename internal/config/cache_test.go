package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func boolPtr(v bool) *bool    { return &v }
func strPtr(v string) *string { return &v }
func intPtr(v int) *int       { return &v }
func int64Ptr(v int64) *int64 { return &v }

func TestCacheConfig_DefaultsAndPointerOverrides(t *testing.T) {
	baseDir := t.TempDir()

	// Default when omitted: isolate is false, dir is <cfgDir>/_cache, include empty.
	resolved, err := ResolveCacheConfig(baseDir, CacheYAMLConfig{})
	require.NoError(t, err)
	assert.False(t, resolved.Isolate)
	assert.Equal(t, filepath.Join(baseDir, "_cache"), resolved.Dir)
	assert.Empty(t, resolved.Include)

	// Global enabled with default include kinds; repo explicitly overrides isolate=false and 0 limits.
	global := CacheYAMLConfig{
		Isolate:     boolPtr(true),
		Dir:         strPtr("custom-cache"),
		MaxDiskMB:   int64Ptr(2048),
		MaxAgeDays:  intPtr(14),
		MinFreeGB:   int64Ptr(25),
		PruneOnIdle: boolPtr(true),
	}
	repo := CacheYAMLConfig{
		Isolate:     boolPtr(false),
		MaxDiskMB:   int64Ptr(0),
		MaxAgeDays:  intPtr(0),
		MinFreeGB:   int64Ptr(0),
		PruneOnIdle: boolPtr(false),
		Include:     []string{},
	}

	gResolved, err := ResolveCacheConfig(baseDir, global)
	require.NoError(t, err)
	assert.True(t, gResolved.Isolate)
	assert.Equal(t, filepath.Join(baseDir, "custom-cache"), gResolved.Dir)
	assert.Equal(t, int64(2048), gResolved.MaxDiskMB)
	assert.Equal(t, 14, gResolved.MaxAgeDays)
	assert.Equal(t, int64(25), gResolved.MinFreeGB)
	assert.True(t, gResolved.PruneOnIdle)
	assert.Equal(t, []string{CacheKindGoBuild, CacheKindGoMod, CacheKindCargo, CacheKindNPM, CacheKindPNPM}, gResolved.Include)
	assert.Equal(t, filepath.Join(baseDir, "custom-cache", "global", "npm"), gResolved.NPMCacheDir())
	assert.Equal(t, filepath.Join(baseDir, "custom-cache", "global", "pnpm-store"), gResolved.PNPMStoreDir())

	rResolved, err := ResolveRepoCacheConfig(baseDir, global, repo)
	require.NoError(t, err)
	assert.False(t, rResolved.Isolate)
	assert.Equal(t, filepath.Join(baseDir, "custom-cache"), rResolved.Dir)
	assert.Equal(t, int64(0), rResolved.MaxDiskMB)
	assert.Equal(t, 0, rResolved.MaxAgeDays)
	assert.Equal(t, int64(0), rResolved.MinFreeGB)
	assert.False(t, rResolved.PruneOnIdle)
	assert.Empty(t, rResolved.Include)
}

func TestCacheConfig_ValidationRejectsInvalidValuesAndTraversal(t *testing.T) {
	baseDir := t.TempDir()
	outside := t.TempDir()

	// Symlink inside baseDir pointing outside must be rejected.
	linkPath := filepath.Join(baseDir, "escape-link")
	require.NoError(t, os.Symlink(outside, linkPath))

	cases := []struct {
		name string
		cfg  CacheYAMLConfig
	}{
		{"relative traversal", CacheYAMLConfig{Dir: strPtr("../outside")}},
		{"nested traversal", CacheYAMLConfig{Dir: strPtr("sub/../../outside")}},
		{"dot dir equals base", CacheYAMLConfig{Dir: strPtr(".")}},
		{"absolute equals base", CacheYAMLConfig{Dir: strPtr(baseDir)}},
		{"filesystem root", CacheYAMLConfig{Dir: strPtr("/")}},
		{"symlink escape", CacheYAMLConfig{Dir: strPtr("escape-link/cache")}},
		{"negative max_disk_mb", CacheYAMLConfig{MaxDiskMB: int64Ptr(-1)}},
		{"negative max_age_days", CacheYAMLConfig{MaxAgeDays: intPtr(-5)}},
		{"negative min_free_gb", CacheYAMLConfig{MinFreeGB: int64Ptr(-2)}},
		{"invalid kind", CacheYAMLConfig{Include: []string{"yarn"}}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate(baseDir)
			assert.Error(t, err)
		})
	}
}

func TestLoadYAMLConfig_WithCache(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.yaml")
	content := `runner:
  name: my-runner
cache:
  isolate: true
  max_disk_mb: 4096
  max_age_days: 7
  min_free_gb: 20
  prune_on_idle: false
  include:
    - go-build
    - cargo
    - npm
    - pnpm
`
	require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	cfg, err := LoadYAMLConfig(cfgPath)
	require.NoError(t, err)
	require.NotNil(t, cfg.Cache.Isolate)
	assert.True(t, *cfg.Cache.Isolate)
	require.NotNil(t, cfg.Cache.PruneOnIdle)
	assert.False(t, *cfg.Cache.PruneOnIdle)
	require.NotNil(t, cfg.Cache.MinFreeGB)
	assert.Equal(t, int64(20), *cfg.Cache.MinFreeGB)

	resolved, err := ResolveCacheConfig(tmpDir, cfg.Cache)
	require.NoError(t, err)
	assert.True(t, resolved.Isolate)
	assert.Equal(t, filepath.Join(tmpDir, "_cache"), resolved.Dir)
	assert.Equal(t, int64(20), resolved.MinFreeGB)
	assert.Equal(t, []string{CacheKindGoBuild, CacheKindCargo, CacheKindNPM, CacheKindPNPM}, resolved.Include)
	assert.True(t, resolved.HasKind(CacheKindGoBuild))
	assert.False(t, resolved.HasKind(CacheKindGoMod))
	assert.True(t, resolved.HasKind(CacheKindCargo))
	assert.True(t, resolved.HasKind(CacheKindNPM))
	assert.True(t, resolved.HasKind(CacheKindPNPM))
}

func TestLoadSupervisorConfig_CacheMerge(t *testing.T) {
	tmpDir := t.TempDir()
	cfgPath := filepath.Join(tmpDir, "config.yaml")
	content := `version: "1"
global:
  cache:
    isolate: true
    dir: shared-cache
    max_disk_mb: 1024
    prune_on_idle: true
repos:
  aim:
    url: https://github.com/example/aim
    cache:
      include:
        - go-build
  disabled_repo:
    url: https://github.com/example/other
    cache:
      isolate: false
      max_disk_mb: 0
      prune_on_idle: false
`
	require.NoError(t, os.WriteFile(cfgPath, []byte(content), 0o600))

	loaded, err := LoadCacheConfig(tmpDir)
	require.NoError(t, err)
	assert.True(t, loaded.MultiRepo)
	assert.True(t, loaded.Global.Isolate)
	assert.Equal(t, filepath.Join(tmpDir, "shared-cache"), loaded.Global.Dir)
	require.Len(t, loaded.Repos, 2)

	byAlias := map[string]RepoCacheEntry{}
	for _, r := range loaded.Repos {
		byAlias[r.Alias] = r
	}
	assert.True(t, byAlias["aim"].Cache.Isolate)
	assert.Equal(t, []string{CacheKindGoBuild}, byAlias["aim"].Cache.Include)
	assert.False(t, byAlias["disabled_repo"].Cache.Isolate)
	assert.Equal(t, int64(0), byAlias["disabled_repo"].Cache.MaxDiskMB)
	assert.False(t, byAlias["disabled_repo"].Cache.PruneOnIdle)
}
