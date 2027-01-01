package main

import (
	"fmt"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/runnerlog"
)

func startRunnerHistory(cfgDir, runsDirFlag string, srv *monitor.Server, retention config.RetentionYAMLConfig, defaultMaxDiskBytes int64) (*runnerlog.Recorder, func()) {
	if srv == nil {
		return nil, func() {}
	}
	store, err := history.NewSQLiteStore(resolveHistoryDBPath(cfgDir, runsDirFlag))
	if err != nil {
		logger.Warn("failed to initialize sqlite history store, continuing without persistence", "error", err)
		return startRunnerEventLog(cfgDir, 0)
	}
	recovered, err := store.RecoverInterruptedRuns()
	if err != nil {
		logger.Warn("failed to recover interrupted runs", "error", err)
	} else if recovered > 0 {
		logger.Info("recovered interrupted runs from prior crash", "count", recovered)
	}
	srv.WithHistoryStore(store)
	maxRuns := 50
	if retention.MaxRuns > 0 {
		maxRuns = retention.MaxRuns
	}
	maxDiskBytes := defaultMaxDiskBytes
	if retention.MaxDiskMB > 0 {
		maxDiskBytes = retention.MaxDiskMB * 1024 * 1024
	}
	srv.WithRetention(maxRuns, maxDiskBytes)
	applyTelemetryRetention(srv, retention)

	events, closeEvents := startRunnerEventLog(cfgDir, recovered)
	return events, func() {
		closeEvents()
		if err := store.Close(); err != nil {
			logger.Error("failed to close sqlite history store", "error", err)
		}
	}
}

func startRunnerEventLog(cfgDir string, recovered int) (*runnerlog.Recorder, func()) {
	// The dashboard reads the canonical config directory even when job history is relocated.
	writer, err := history.NewRunnerEventWriter(resolveHistoryDBPath(cfgDir, ""))
	if err != nil {
		logger.Warn("failed to open runner event store", "error", err)
		return nil, func() {}
	}
	events := runnerlog.New(writer)
	events.Info("daemon", fmt.Sprintf("Daemon started, version %s", GetVersion()))
	events.RecoveredRuns(recovered)
	return events, func() {
		events.Info("daemon", "Daemon stopped")
		events.Close()
		if err := writer.Close(); err != nil {
			logger.Error("failed to close runner event store", "error", err)
		}
	}
}
