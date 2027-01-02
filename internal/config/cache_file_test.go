package config

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSaveCacheIsolationAndLimit(t *testing.T) {
	tests := []struct {
		name, content string
		on            bool
		wantMB        int64
	}{
		{"no file", "", true, 20480},
		{"one repository, limit absent", singleCommented, true, 20480},
		{"several, limit absent", multiCommented, true, 20480},
		{"one repository, limit removed", "# mine\ncache:\n  max_disk_mb: 0 # none\n", true, 0},
		{"several, limit set", "version: \"1\"\nglobal:\n  cache:\n    max_disk_mb: 5000 # five\nrepos:\n  one:\n    url: https://github.com/o/one\n", true, 5000},
		{"off adds no limit", "cache:\n  isolate: true\n", false, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			if tc.content != "" {
				writeFile(t, path, tc.content)
			}
			require.NoError(t, SaveCacheIsolation(dir, tc.on))

			got, err := LoadCacheConfig(dir)
			require.NoError(t, err)
			assert.Equal(t, tc.on, got.Isolate)
			assert.Equal(t, tc.wantMB, got.MaxDiskMB)
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			for _, comment := range yamlComment.FindAllString(tc.content, -1) {
				assert.Contains(t, string(data), comment[1:])
			}
		})
	}
}

func TestSaveCacheLimit(t *testing.T) {
	for name, content := range map[string]string{"one repository": singleCommented, "several": multiCommented} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			writeFile(t, path, content)
			for _, mb := range []int64{3072, 0} {
				require.NoError(t, SaveCacheLimit(dir, mb))
				got, err := LoadCacheConfig(dir)
				require.NoError(t, err)
				assert.Equal(t, mb, got.MaxDiskMB)
			}
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Contains(t, string(data), "max_disk_mb: 0")
			require.NoError(t, SaveCacheIsolation(dir, true))
			got, err := LoadCacheConfig(dir)
			require.NoError(t, err)
			assert.Zero(t, got.MaxDiskMB, "a removed limit stays removed")
		})
	}
}

func TestSavesAtOnceLoseNothing(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			assert.NoError(t, SaveRetention(dir, 7, 8, 9))
		}()
		go func() {
			defer wg.Done()
			assert.NoError(t, SaveCacheIsolation(dir, true))
		}()
	}
	wg.Wait()
	got, err := LoadCacheConfig(dir)
	require.NoError(t, err)
	assert.True(t, got.Isolate)
	limits, _, err := LoadRetention(dir)
	require.NoError(t, err)
	assert.Equal(t, 7, limits.MaxRuns)
}
