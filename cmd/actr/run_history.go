package main

import (
	"fmt"
	"path/filepath"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/runnerlog"
)

func startRunnerHistory(cfgDir, runsDirFlag string, srv *monitor.Server, retention config.RetentionYAMLConfig) (*runnerlog.Recorder, func()) {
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
	// The same test as the daemon start uses, so the page and the daemon get the same defaults.
	multiRepo := config.IsMultiRepoConfig(filepath.Join(cfgDir, "config.yaml")) ||
		config.IsMultiRepoConfig(filepath.Join(cfgDir, "config.yml"))
	limits := retention.WithDefaults(multiRepo)
	srv.WithRetention(limits.MaxRuns, limits.MaxDiskMB*1024*1024)
	applyTelemetryRetention(srv, limits)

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
