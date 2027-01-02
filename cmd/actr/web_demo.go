package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/demo"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
)

func configureDemoWeb(ctx context.Context, cfg *web.ServerConfig, masker web.Masker) (func(), error) {
	dir, err := os.MkdirTemp("", "actr-demo-web-")
	if err != nil {
		return nil, fmt.Errorf("create demo temp dir: %w", err)
	}
	store, err := history.NewSQLiteStore(filepath.Join(dir, "history.db"))
	if err != nil {
		_ = os.RemoveAll(dir)
		return nil, fmt.Errorf("create demo store: %w", err)
	}
	daemon := &demoDaemonController{ctx: ctx, socket: filepath.Join(dir, "daemon.sock"), store: store}
	cleanup := func() {
		_ = daemon.Stop()
		_ = store.Close()
		_ = os.RemoveAll(dir)
	}
	if err := demo.SeedHistoryStore(store); err != nil {
		cleanup()
		return nil, fmt.Errorf("seed demo store: %w", err)
	}
	if err := seedDemoRunnerEvents(store); err != nil {
		cleanup()
		return nil, fmt.Errorf("seed demo runner events: %w", err)
	}
	cfg.DaemonLogPath = filepath.Join(dir, "daemon.log")
	if err := seedDemoDaemonLog(cfg.DaemonLogPath); err != nil {
		cleanup()
		return nil, fmt.Errorf("seed demo daemon log: %w", err)
	}
	if err := daemon.Start(); err != nil {
		cleanup()
		return nil, err
	}

	adapter := &monitorClientAdapter{client: monitor.NewClient(daemon.socket)}
	cfg.EventSubscriber = adapter
	cfg.MetricsProvider = adapter
	cfg.UptimeProvider = adapter
	cfg.DemoMode = true
	cfg.MaxConcurrentJobs = demoMaxConcurrentJobs()
	cfg.RunStore = &historyRunStoreAdapter{store: store, demoMode: true}
	cfg.RunnerProvider = &demoRunnerProvider{daemon: daemon}
	cfg.DaemonController = daemon
	cfg.Storage = newDemoStorageManager()
	cfg.Limits = newDemoLimitsManager()
	cfg.Updates = newDemoUpdateManager()
	secrets := newDemoSecretManager()
	cfg.SecretManager = secrets
	for _, secret := range secrets.listSecretsInternal() {
		masker.AddMask(secret.Value)
	}
	return cleanup, nil
}

type demoRunnerProvider struct {
	daemon *demoDaemonController
}

func (d *demoRunnerProvider) GetRunners(ctx context.Context) ([]web.RunnerInfo, error) {
	runners := []web.RunnerInfo{
		{
			Repo: "adrijshikhar/cxstatusline", Name: "cxstatusline-runner-darwin-01",
			Labels: []string{"self-hosted", "macOS", "ARM64", "actr"}, MaxConcurrency: 4, Status: "idle",
		},
		{
			Repo: "adrijshikhar/aim", Name: "aim-runner-linux-02",
			Labels: []string{"self-hosted", "Linux", "X64", "docker"}, MaxConcurrency: 4, Status: "idle",
		},
	}
	if d.daemon == nil {
		return runners, nil
	}
	state, _ := d.daemon.Status()
	for i, alias := range []string{"cxstatusline", "aim"} {
		if state == "stopped" {
			runners[i].Status = "offline"
			continue
		}
		_, active, err := d.daemon.store.QueryRunsContext(ctx, 1, 0, alias, "running")
		if err != nil {
			return nil, err
		}
		_, queued, err := d.daemon.store.QueryRunsContext(ctx, 1, 0, alias, "queued")
		if err != nil {
			return nil, err
		}
		runners[i].QueuedJobs = queued
		runners[i].ActiveSlots = active
		if active > 0 {
			runners[i].Status = "busy"
		}
	}
	return runners, nil
}

func demoMaxConcurrentJobs() int {
	runners, _ := (&demoRunnerProvider{}).GetRunners(context.Background())
	total := 0
	for _, runner := range runners {
		total += runner.MaxConcurrency
	}
	return total
}

type demoDaemonController struct {
	mu     sync.Mutex
	ctx    context.Context
	socket string
	store  *history.SQLiteStore
	server *monitor.Server
	close  func()
}

func (d *demoDaemonController) Status() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.server == nil {
		return "stopped", nil
	}
	return "running", nil
}

func (d *demoDaemonController) Start() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.server != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(d.ctx)
	srv, wait, err := demo.StartServerWithStoreWait(ctx, d.socket, d.store)
	if err != nil {
		cancel()
		return err
	}
	d.server = srv
	d.close = func() {
		cancel()
		wait()
	}
	return nil
}

func (d *demoDaemonController) Stop() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.server == nil {
		return nil
	}
	d.close()
	err := d.server.Stop()
	d.server = nil
	_, recoveryErr := d.store.RecoverInterruptedRuns()
	return errors.Join(err, recoveryErr)
}

func demoRunMetrics(run *history.RunRecord) []*monitor.TelemetrySample {
	const points = 20
	samples := make([]*monitor.TelemetrySample, 0, points+1)
	for i := 0; i <= points; i++ {
		fraction := float64(i) / points
		samples = append(samples, &monitor.TelemetrySample{
			Timestamp:        run.StartedAt.Add(run.EndedAt.Sub(run.StartedAt) * time.Duration(i) / points),
			StepCPU:          run.MetricsSummary.PeakCPUPercent * (0.35 + 0.65*fraction),
			StepRSSBytes:     uint64(float64(run.MetricsSummary.PeakRSSBytes) * (0.5 + 0.5*fraction)),
			DiskWriteRate:    uint64(2+i%4) * 1024 * 1024,
			StepDiskReadRate: uint64(5+i%3*2) * 1024 * 1024,
			NetRxRate:        512 * 1024,
			NetTxRate:        128 * 1024,
		})
	}
	return samples
}
