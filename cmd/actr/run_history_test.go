package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRunnerEventLogRemainsReadableWithCustomRunHistory(t *testing.T) {
	configDir, runsDir := t.TempDir(), t.TempDir()
	runPath := filepath.Join(runsDir, "history.db")
	previous, err := history.NewSQLiteStore(runPath)
	require.NoError(t, err)
	require.NoError(t, previous.RecordRun(&monitor.RunMetadata{
		ID: "previous-run", Name: "Previous run", Status: monitor.StatusRunning, StartedAt: time.Now().Add(-time.Hour),
	}))
	require.NoError(t, previous.Close())

	server := monitor.NewServer(filepath.Join(configDir, "daemon.sock"), "test")
	events, closeHistory := startRunnerHistory(configDir, runsDir, server, config.RetentionYAMLConfig{}, 200*1024*1024)
	require.NotNil(t, events)
	events.Connected("test")
	closeHistory()

	webStore, err := history.NewSQLiteStore(filepath.Join(configDir, "history.db"))
	require.NoError(t, err)
	defer func() { _ = webStore.Close() }()
	page, err := webStore.ListRunnerEvents(t.Context(), history.RunnerEventQuery{Limit: 150})
	require.NoError(t, err)
	require.Len(t, page.Events, 4)
	assert.Contains(t, page.Events[0].Message, "Daemon started, version ")
	assert.Equal(t, "1 run was interrupted when the daemon stopped", page.Events[1].Message)
	assert.Equal(t, "Connected to GitHub", page.Events[2].Message)
	assert.Equal(t, "Daemon stopped", page.Events[3].Message)

	runStore, err := history.NewSQLiteStore(runPath)
	require.NoError(t, err)
	defer func() { _ = runStore.Close() }()
	run, err := runStore.GetRun("previous-run")
	require.NoError(t, err)
	assert.Equal(t, history.StatusInterrupted, run.Status)
}
