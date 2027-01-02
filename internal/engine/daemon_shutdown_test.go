package engine

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/adrijshikhar/actr/internal/driver"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDaemonShutdownInterruptsRunAndRunningStep(t *testing.T) {
	sockDir, err := os.MkdirTemp("", "actr-shutdown-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sockPath := filepath.Join(sockDir, "mon.sock")
	store, err := history.NewSQLiteStore(filepath.Join(t.TempDir(), "history.db"))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, store.Close()) })
	srv := monitor.NewServer(sockPath, "test").WithHistoryStore(store)
	require.NoError(t, srv.Start())
	t.Cleanup(func() { assert.NoError(t, srv.Stop()) })
	ctx, cancel := WithDaemonJobContext(context.Background())
	defer cancel(nil)
	d := &mockDriver{executeFunc: func(context.Context, *driver.StepSpec, io.Writer, io.Writer) (*driver.StepResult, error) {
		cancel(ErrDaemonShutdown)
		return nil, context.Canceled
	}}
	coord := NewCoordinator(d, nil, t.TempDir()).WithTracer(nil)
	coord.SetMonitorServer(srv)
	job := &protocol.JobSpecification{
		JobID: "job-shutdown",
		Steps: []protocol.JobStep{
			{ID: "running", Script: "sleep 10"},
			{ID: "queued", Script: "echo queued"},
		},
	}

	res, err := coord.ExecuteJob(ctx, job, "", "")
	require.NoError(t, err)
	assert.Equal(t, "cancelled", res.Conclusion)
	require.Len(t, res.StepResults, 1)
	assert.Equal(t, "cancelled", res.StepResults[0].Conclusion)
	assert.True(t, res.Interrupted)
	wire, err := json.Marshal(res)
	require.NoError(t, err)
	assert.JSONEq(t, `{"jobId":"job-shutdown","planId":"","conclusion":"canceled","stepResults":[{"external_id":"running","id":"running","conclusion":"canceled","exitCode":1}]}`, string(wire))

	run, err := store.GetRun(job.JobID)
	require.NoError(t, err)
	require.NotNil(t, run)
	assert.Equal(t, monitor.StatusInterrupted, run.Status)
	require.Len(t, run.Steps, 2)
	assert.Equal(t, monitor.StatusInterrupted, run.Steps[0].Status)
	assert.Equal(t, monitor.StatusQueued, run.Steps[1].Status)
}
