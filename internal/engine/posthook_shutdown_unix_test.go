//go:build unix

package engine

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/driver"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type staticAction string

func (a staticAction) Resolve(context.Context, *protocol.StepReference) (string, error) {
	return string(a), nil
}

type shellAsNode struct{}

func (shellAsNode) Detect(context.Context) (string, error) { return "/bin/sh", nil }

// A shutdown after the last step skips the post hooks. The job must not report success then.
func TestExecuteJob_ShutdownBeforePostHooksIsNotSuccess(t *testing.T) {
	actionDir := t.TempDir()
	marker := filepath.Join(actionDir, "post-ran")
	require.NoError(t, os.WriteFile(filepath.Join(actionDir, "action.yml"),
		[]byte("name: a\nruns:\n  using: node20\n  main: main.js\n  post: post.js\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(actionDir, "main.js"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(actionDir, "post.js"), []byte("touch "+marker+"\n"), 0o600))

	ctx, shutdown := WithDaemonJobContext(context.Background())
	defer shutdown(nil)
	mock := &mockDriver{executeFunc: func(_ context.Context, step *driver.StepSpec, _, _ io.Writer) (*driver.StepResult, error) {
		// A FIFO as output file: its open returns once the coordinator reads the finished step's files.
		path := step.Environment["GITHUB_OUTPUT"]
		require.NoError(t, os.Remove(path))
		require.NoError(t, syscall.Mkfifo(path, 0o600))
		go func() {
			f, err := os.OpenFile(path, os.O_WRONLY, 0)
			if err == nil {
				shutdown(ErrDaemonShutdown)
				_ = f.Close()
			}
		}()
		return &driver.StepResult{}, nil
	}}
	coord := NewCoordinator(mock, nil, t.TempDir()).WithActionResolver(staticAction(actionDir)).WithNodeDetector(shellAsNode{})

	resp, err := coord.ExecuteJob(ctx, &protocol.JobSpecification{JobID: "j", PlanID: "p", Steps: []protocol.JobStep{
		{ID: "act", Reference: &protocol.StepReference{Name: "owner/action", Version: "v1"}},
		{ID: "last", Script: "true"},
	}}, "", "")
	require.NoError(t, err)
	assert.NoFileExists(t, marker, "post hooks are skipped at shutdown")
	assert.Equal(t, "cancelled", resp.Conclusion)
}

// A cancel while the post hooks run must not end as success.
func TestExecuteJob_CancelDuringPostHooksIsNotSuccess(t *testing.T) {
	actionDir := t.TempDir()
	started, goOn := filepath.Join(actionDir, "started"), filepath.Join(actionDir, "go-on")
	require.NoError(t, os.WriteFile(filepath.Join(actionDir, "action.yml"),
		[]byte("name: a\nruns:\n  using: node20\n  main: main.js\n  post: post.js\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(actionDir, "main.js"), nil, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(actionDir, "post.js"),
		[]byte("touch "+started+"\nwhile [ ! -e "+goOn+" ]; do sleep 0.01; done\n"), 0o600))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		for ctx.Err() == nil {
			if _, err := os.Stat(started); err == nil {
				cancel()
			}
			time.Sleep(time.Millisecond)
		}
		_ = os.WriteFile(goOn, nil, 0o600)
	}()
	coord := NewCoordinator(&mockDriver{}, nil, t.TempDir()).WithActionResolver(staticAction(actionDir)).WithNodeDetector(shellAsNode{})

	resp, err := coord.ExecuteJob(ctx, &protocol.JobSpecification{JobID: "j", PlanID: "p", Steps: []protocol.JobStep{
		{ID: "act", Reference: &protocol.StepReference{Name: "owner/action", Version: "v1"}},
	}}, "", "")
	require.NoError(t, err)
	assert.FileExists(t, goOn)
	assert.Equal(t, "cancelled", resp.Conclusion)
}
