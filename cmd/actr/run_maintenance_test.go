package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/adrijshikhar/actr/internal/supervisor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMaintenanceSchedule_Due(t *testing.T) {
	var s maintenanceSchedule
	start := time.Now()

	assert.True(t, s.due(start), "first round")
	assert.False(t, s.due(start.Add(supervisor.MaintenanceInterval-time.Second)))
	assert.True(t, s.due(start.Add(supervisor.MaintenanceInterval)))

	s.jobDone()
	assert.True(t, s.due(start.Add(supervisor.MaintenanceInterval+time.Second)), "after a job")
}

// oneJobBroker hands over one job and stops the daemon at the poll after it.
type oneJobBroker struct {
	mockBrokerClient
	polls  int
	onPoll func(poll int)
}

func (b *oneJobBroker) GetMessage(ctx context.Context, status protocol.RunnerStatus, _, _, _ string) (*protocol.BrokerMessage, error) {
	if status == protocol.StatusBusy { // like GitHub, no job for a busy runner
		<-ctx.Done()
		return nil, ctx.Err()
	}
	b.polls++
	b.onPoll(b.polls)
	if b.polls == 1 {
		return &protocol.BrokerMessage{MessageID: 1, MessageType: "RunnerJobRequest"}, nil
	}
	return nil, context.Canceled
}

type coordinatorFunc func()

func (f coordinatorFunc) ExecuteJob(context.Context, *protocol.JobSpecification, string, string) (*protocol.CompleteJobRequest, error) {
	f()
	return &protocol.CompleteJobRequest{Conclusion: "success"}, nil
}

func TestRunCommand_DeletesCacheAboveLimitBetweenJobs(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, name := range []string{"PNPM_HOME", "GOCACHE", "GOMODCACHE", "npm_config_cache",
		"npm_config_store_dir", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(name, "")
	}
	configDir, _ := createTestConfigDir(t, "http://127.0.0.1:1")
	require.NoError(t, os.WriteFile(filepath.Join(configDir, "config.yaml"),
		[]byte("cache:\n  isolate: true\n  max_disk_mb: 1\n"), 0o600))

	goBuild := filepath.Join(configDir, "_cache", "global", "go-build", "obj")
	fill := func() {
		require.NoError(t, os.MkdirAll(filepath.Dir(goBuild), 0o755))
		require.NoError(t, os.WriteFile(goBuild, make([]byte, 1200*1024), 0o644))
	}
	fill()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	polls := 0
	ctx = WithBrokerClient(ctx, &oneJobBroker{onPoll: func(poll int) {
		polls = poll
		assert.NoFileExists(t, goBuild, "poll %d", poll)
		if poll == 2 {
			cancel()
		}
	}})
	ctx = WithRunServiceClient(ctx, &mockRunServiceClient{})
	ctx = WithCoordinator(ctx, coordinatorFunc(fill))

	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(ctx, []string{"run", "--config-dir", configDir}, &stdout, &stderr)

	assert.Equal(t, 0, code, stderr.String())
	assert.Equal(t, 2, polls)
}
