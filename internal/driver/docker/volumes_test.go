package docker

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/adrijshikhar/actr/internal/driver"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func volumeJob(workspace, temp, volume string) *driver.JobContext {
	return &driver.JobContext{
		JobID:        "job",
		WorkspaceDir: workspace,
		TempDir:      temp,
		Container:    &protocol.JobContainer{Image: "ubuntu:22.04", Volumes: []string{volume}},
	}
}

func TestPrepareJob_Volumes(t *testing.T) {
	root := t.TempDir()
	c := filepath.Join(root, "cfg")
	workspace := filepath.Join(c, "_work", "job")
	temp := filepath.Join(c, "_work", "_temp", "job")
	for _, dir := range []string{workspace, filepath.Join(temp, "sub")} {
		require.NoError(t, os.MkdirAll(dir, 0o755))
	}
	require.NoError(t, os.WriteFile(filepath.Join(c, "auth.json"), nil, 0o600))
	link := filepath.Join(root, "L")
	require.NoError(t, os.Symlink(c, link))
	require.NoError(t, os.Symlink(c, filepath.Join(workspace, "out")))
	require.NoError(t, os.Symlink(filepath.Join(c, "later"), filepath.Join(root, "dangling")))
	data := t.TempDir()

	tests := []struct {
		name    string
		config  string
		volume  string
		refused bool
	}{
		{"config dir", c, c + ":/x", true},
		{"parent", c, root + ":/x:ro", true},
		{"file", c, filepath.Join(c, "auth.json") + ":/x", true},
		{"link", c, link + ":/x", true},
		{"through link", c, filepath.Join(link, "x") + ":/x", true},
		{"missing path", c, filepath.Join(c, "new", "dir") + ":/x", true},
		{"missing path through link", c, filepath.Join(link, "new") + ":/x", true},
		{"link in workspace", c, filepath.Join(workspace, "out") + ":/x", true},
		{"link to a missing path", c, filepath.Join(root, "dangling") + ":/x", true},
		{"below a file", c, filepath.Join(c, "auth.json", "x") + ":/x", true},
		{"config dir given as link", link, c + ":/x", true},
		{"parent of a linked config dir", link, root + ":/x", true},
		{"workspace", c, workspace + ":/x", false},
		{"below temp", c, filepath.Join(temp, "sub") + ":/x", false},
		{"missing path in workspace", c, filepath.Join(workspace, "cache") + ":/x", false},
		{"named volume", c, "my-cache:/cache", false},
		{"no target", c, "/data", false},
		{"other dir", c, data + ":/x", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockCli := newMockDockerClient()
			d := NewDriver(mockCli, true).WithConfigDirs("", tt.config)
			err := d.PrepareJob(context.Background(), volumeJob(workspace, temp, tt.volume))
			if !tt.refused {
				require.NoError(t, err)
				assert.Contains(t, mockCli.createdHostConfig.Binds, tt.volume)
				return
			}
			require.ErrorContains(t, err, strconv.Quote(tt.volume))
			assert.ErrorContains(t, err, "actr config folder")
			assert.Nil(t, mockCli.createdHostConfig)
		})
	}
}

func TestDriver_CloneKeepsConfigDirs(t *testing.T) {
	c := t.TempDir()
	d := NewDriver(newMockDockerClient(), true).WithConfigDirs(c).Clone()
	err := d.PrepareJob(context.Background(), volumeJob("", "", c+":/x"))
	require.ErrorContains(t, err, "actr config folder")
}
