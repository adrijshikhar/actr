package main

import (
	"context"
	"time"

	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/web"
)

var _ web.RunnerEventStore = (*historyRunStoreAdapter)(nil)

func (a *historyRunStoreAdapter) ListRunnerEvents(ctx context.Context, query history.RunnerEventQuery) (history.RunnerEventPage, error) {
	return a.store.ListRunnerEvents(ctx, query)
}

func (a *historyRunStoreAdapter) RunnerEventCursor(ctx context.Context) (int64, error) {
	return a.store.RunnerEventCursor(ctx)
}

func (a *historyRunStoreAdapter) RunnerEventsSince(ctx context.Context, query history.RunnerEventQuery, cursor int64) ([]history.RunnerEventChange, error) {
	return a.store.RunnerEventsSince(ctx, query, cursor)
}

func seedDemoRunnerEvents(store *history.SQLiteStore) error {
	const (
		mac   = "cxstatusline-runner-darwin-01"
		linux = "aim-runner-linux-02"
	)
	now := time.Now().UTC()
	events := []history.RunnerEvent{
		{Level: "info", Runner: "daemon", Message: "Daemon started, version " + GetVersion()},
		{Level: "warning", Runner: "daemon", Message: "1 run was interrupted when the daemon stopped"},
		{Level: "info", Runner: mac, Message: "Connected to GitHub"},
		{Level: "info", Runner: linux, Message: "Connected to GitHub"},
	}
	for range 40 {
		events = append(events,
			history.RunnerEvent{Level: "info", Runner: mac, Message: "Job started: Release"},
			history.RunnerEvent{Level: "info", Runner: linux, Message: "Job started: CI"},
			history.RunnerEvent{Level: "info", Runner: linux, Message: "Job finished: CI, succeeded after 1m 12s"},
			history.RunnerEvent{Level: "info", Runner: mac, Message: "Job finished: Release, succeeded after 2m 14s"},
		)
	}
	events = append(events,
		history.RunnerEvent{Level: "warning", Runner: linux, Message: "GitHub closed the session, connecting again", Count: 14},
		history.RunnerEvent{Level: "error", Runner: mac, Message: "Cannot reach GitHub: TLS handshake timeout"},
		history.RunnerEvent{Level: "info", Runner: mac, Message: "Connected to GitHub"},
		history.RunnerEvent{Level: "info", Runner: mac, Message: "Job started: release-prebuilt", RunID: "job-live-1"},
	)
	for i, event := range events {
		event.At = now.Add(-time.Duration(len(events)-i) * time.Minute)
		if event.Count > 1 {
			event.LastAt = event.At.Add(28 * time.Second)
		}
		if _, err := store.RecordRunnerEvent(context.Background(), event); err != nil {
			return err
		}
	}
	return nil
}
