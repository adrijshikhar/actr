package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

const singleCommented = `# top comment
runner:
  name: mine # line comment
# before retention
retention:
  # runs comment
  max_runs: 20 # keep twenty
  max_telemetry_rows: 999
  unknown_key: keep
limits:
  cpu: "2"
custom: [a, b]
# trailing comment
`

const multiCommented = `# supervisor
version: "1"
global:
  max_concurrent_jobs: 3 # three
  # no retention yet
repos:
  one:
    url: https://github.com/o/one # the repo
`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(content), 0o640))
}

func TestLoadRetention(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		multi bool
		want  RetentionYAMLConfig
	}{
		{"no file", nil, false, RetentionYAMLConfig{MaxRuns: 50, MaxDiskMB: 200, MaxTelemetryDays: 30}},
		{"single", map[string]string{"config.yaml": singleCommented}, false, RetentionYAMLConfig{MaxRuns: 20, MaxDiskMB: 200, MaxTelemetryDays: 30, MaxTelemetryRows: 999}},
		{"multi", map[string]string{"config.yml": multiCommented}, true, RetentionYAMLConfig{MaxRuns: 50, MaxDiskMB: 500, MaxTelemetryDays: 30}},
		{"multi yml wins over single yaml", map[string]string{"config.yaml": singleCommented, "config.yml": multiCommented}, true, RetentionYAMLConfig{MaxRuns: 50, MaxDiskMB: 500, MaxTelemetryDays: 30}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, content := range tc.files {
				writeFile(t, filepath.Join(dir, name), content)
			}
			got, multi, err := LoadRetention(dir)
			require.NoError(t, err)
			assert.Equal(t, tc.multi, multi)
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestSaveRetentionKeepsEverythingElse(t *testing.T) {
	tests := []struct {
		name, file, content string
		comments            []string
	}{
		{"single", "config.yaml", singleCommented, []string{"# top comment", "# line comment", "# before retention", "# runs comment", "# keep twenty", "# trailing comment"}},
		{"multi", "config.yml", multiCommented, []string{"# supervisor", "# three", "# no retention yet", "# the repo"}},
		{"only comments", "config.yaml", "# nothing here\n# at all\n", []string{"# nothing here", "# at all"}},
		{"empty retention", "config.yaml", "retention: # none\ncustom: 1\n", []string{"# none"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tc.file)
			writeFile(t, path, tc.content)
			require.NoError(t, SaveRetention(dir, 7, 8, 9))

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			for _, comment := range tc.comments {
				assert.Contains(t, string(data), comment)
			}
			got, multi, err := LoadRetention(dir)
			require.NoError(t, err)
			assert.Equal(t, [3]int{7, 8, 9}, [3]int{got.MaxRuns, int(got.MaxDiskMB), got.MaxTelemetryDays})

			var before, after map[string]any
			require.NoError(t, yaml.Unmarshal([]byte(tc.content), &before))
			require.NoError(t, yaml.Unmarshal(data, &after))
			assert.Equal(t, stripLimits(before, multi), stripLimits(after, multi))
			if runtime.GOOS != "windows" {
				info, err := os.Stat(path)
				require.NoError(t, err)
				assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
			}
		})
	}
}

func TestSaveRetentionNewFile(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, SaveRetention(dir, 7, 8, 9))
	path := filepath.Join(dir, "config.yaml")

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "retention:\n  max_runs: 7\n  max_disk_mb: 8\n  max_telemetry_days: 9\n", string(data))
	assert.False(t, IsMultiRepoConfig(path))
	loaded, err := LoadYAMLConfig(path)
	require.NoError(t, err)
	assert.Equal(t, 7, loaded.Retention.MaxRuns)
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
}

func TestSaveRetentionKeepsLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need rights on windows")
	}
	for name, content := range map[string]string{"existing target": singleCommented, "missing target": ""} {
		t.Run(name, func(t *testing.T) {
			dir, other := t.TempDir(), t.TempDir()
			target := filepath.Join(other, "real.yaml")
			if content != "" {
				writeFile(t, target, content)
			}
			link := filepath.Join(dir, "config.yaml")
			require.NoError(t, os.Symlink(target, link))
			require.NoError(t, SaveRetention(dir, 7, 8, 9))

			info, err := os.Lstat(link)
			require.NoError(t, err)
			assert.NotZero(t, info.Mode()&os.ModeSymlink)
			data, err := os.ReadFile(target)
			require.NoError(t, err)
			assert.Contains(t, string(data), "max_runs: 7")
		})
	}
}

func TestSaveRetentionRefusesWhatItCannotKeep(t *testing.T) {
	for name, content := range map[string]string{
		"not yaml":        "retention: [\n",
		"wrong type":      "retention:\n  max_runs: many\n",
		"second document": "retention:\n  max_runs: 2\n---\nother: 1\n",
		"alias section":   "base: &b\n  max_runs: 2\nretention: *b\n",
		"shared value":    "retention:\n  max_runs: &n 2\nother: *n\n",
		"list":            "- a\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "config.yaml")
			writeFile(t, path, content)
			require.Error(t, SaveRetention(dir, 7, 8, 9))
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, content, string(data))
		})
	}
}

func stripLimits(doc map[string]any, multi bool) map[string]any {
	parent := doc
	if multi {
		parent, _ = doc["global"].(map[string]any)
	}
	if parent == nil {
		parent = map[string]any{}
	}
	section, _ := parent["retention"].(map[string]any)
	for _, key := range []string{"max_runs", "max_disk_mb", "max_telemetry_days"} {
		delete(section, key)
	}
	if len(section) == 0 {
		delete(parent, "retention")
	}
	if len(doc) == 0 {
		return nil
	}
	return doc
}
