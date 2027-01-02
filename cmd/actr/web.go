package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/vault"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/spf13/cobra"
)

var (
	webInstallFunc   = service.InstallWeb
	webUninstallFunc = service.UninstallWeb
	webStatusFunc    = service.StatusWeb
	webStartFunc     = service.StartWeb
	webStopFunc      = service.StopWeb
)

var errWebNotInstalled = errors.New(`The dashboard is not installed. Run "actr web install" first.`) //nolint:staticcheck // shown to the user as it is

// applyWebYAMLDefaults takes the port and host of web.yaml where no option was given.
// Port 0 stays here for a free port; a managed service turns it into service.DefaultWebPort.
func applyWebYAMLDefaults(cmd *cobra.Command, cfg config.WebYAMLConfig, port *int, host *string) error {
	if !cmd.Flags().Changed("port") && cfg.Port != nil {
		*port = *cfg.Port
	}
	if *port < 0 || *port > 65535 {
		return fmt.Errorf("invalid port %d: port must be between 0 and 65535", *port)
	}
	if !cmd.Flags().Changed("host") && strings.TrimSpace(cfg.Host) != "" {
		*host = strings.TrimSpace(cfg.Host)
	}
	return nil
}

func webDisplayHost(host string) string {
	trimmed := strings.Trim(strings.TrimSpace(host), "[]")
	if trimmed == "" || trimmed == "0.0.0.0" {
		return service.DefaultWebHost
	}
	if trimmed == "::" {
		return "::1"
	}
	return trimmed
}

type webOptions struct {
	port      int
	host      string
	publicURL string
	allowHTTP bool
	noOpen    bool
	demoMode  bool
	managed   bool
	cfgDir    string
}

func effectivePort(port int, managed bool) int {
	if managed && port == 0 {
		return service.DefaultWebPort
	}
	return port
}

func newWebCmd() *cobra.Command {
	var (
		o             webOptions
		configDirFlag string
	)

	cmd := &cobra.Command{
		Use:   "web [flags]",
		Short: "Run the actr web dashboard",
		Long: `Run the actr web dashboard in this terminal until Ctrl+C.
If a dashboard already runs for the config folder, it is opened instead.

To run it in the background as an OS service:
  actr web install
  actr web start
  actr web status
  actr web stop
  actr web uninstall

Examples:
  actr web
  actr web --demo
  actr web --no-open --port 18500
  actr web --host 0.0.0.0`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			o.cfgDir = resolveConfigDir(configDirFlag, cmd.Flags().Changed("config-dir"))
			cfg, err := config.LoadWebYAMLConfig(o.cfgDir)
			if err != nil {
				return err
			}
			if err := applyWebYAMLDefaults(cmd, cfg, &o.port, &o.host); err != nil {
				return err
			}
			if !cmd.Flags().Changed("public-url") {
				o.publicURL = strings.TrimSpace(cfg.PublicURL)
			}
			if err := (config.WebYAMLConfig{PublicURL: o.publicURL}).Validate(); err != nil {
				return err
			}
			o.allowHTTP = cfg.AllowHTTP
			o.port = effectivePort(o.port, o.managed)
			return runWebForeground(cmd, o)
		},
	}

	f := cmd.Flags()
	f.IntVarP(&o.port, "port", "p", service.DefaultWebPort, "port to listen on")
	f.StringVar(&o.host, "host", service.DefaultWebHost, "host/interface to bind on")
	f.StringVar(&o.publicURL, "public-url", "", "HTTPS address that people use")
	f.BoolVar(&o.noOpen, "no-open", false, "do not open browser automatically")
	f.BoolVar(&o.demoMode, "demo", false, "run web dashboard with simulated live workflow execution and telemetry")
	f.BoolVar(&o.managed, "managed", false, "internal: mark process as managed by an OS service")
	_ = f.MarkHidden("managed")
	f.StringVar(&configDirFlag, "config-dir", config.DefaultConfigDir(), "path to directory containing runner configuration and daemon socket")
	_ = cmd.MarkFlagDirname("config-dir")

	cmd.AddCommand(
		newWebStartCmd(),
		newWebStopCmd(),
		newWebStatusCmd(),
		newWebInstallCmd(),
		newWebUninstallCmd(),
	)

	return cmd
}

func newWebUninstallCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "uninstall",
		Short: "Uninstall the actr web dashboard OS service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := webUninstallFunc(); err != nil {
				return fmt.Errorf("uninstall web service: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Web service uninstalled successfully")
			return nil
		},
	}
}

// webServiceState is the state of the OS service; a system without one has none installed.
func webServiceState() (string, error) {
	status, err := webStatusFunc()
	if errors.Is(err, service.ErrUnsupportedOS) {
		return "not installed", nil
	}
	if err != nil {
		return "", fmt.Errorf("check web service status: %w", err)
	}
	if status == "installed/stopped" {
		return "stopped", nil
	}
	return status, nil
}

func newWebStartCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "start",
		Short: "Start the installed dashboard service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			state, err := webServiceState()
			if err != nil {
				return err
			}
			switch state {
			case "not installed":
				return errWebNotInstalled
			case "running", "starting", "stopping":
				fmt.Fprintf(cmd.OutOrStdout(), "Dashboard: %s\n", state)
				return nil
			}
			if err := webStartFunc(); err != nil {
				return fmt.Errorf("start web service: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Dashboard started")
			return nil
		},
	}
}

func newWebStopCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stop",
		Short: "Stop the installed dashboard service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			state, err := webServiceState()
			if err != nil {
				return err
			}
			if state == "not installed" || state == "stopped" {
				fmt.Fprintf(cmd.OutOrStdout(), "Dashboard: %s\n", state)
				return nil
			}
			if err := webStopFunc(); err != nil {
				return fmt.Errorf("stop web service: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Dashboard stopped")
			return nil
		},
	}
}

func maybePrintHeadlessWebTip(cmd *cobra.Command, host string) {
	if isHeadlessFunc() && isTerminalFunc(os.Stdout.Fd()) && isLoopbackHost(host) {
		fmt.Fprintln(cmd.ErrOrStderr(), `Tip: Headless host detected; for remote access run "actr web install --host 0.0.0.0", or with --public-url for an HTTPS address.`)
	}
}

func newWebStatusCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show the state of the dashboard service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := config.LoadWebYAMLConfig(resolveConfigDir("", false))
			if err != nil {
				return err
			}
			state, err := webServiceState()
			if err != nil {
				return err
			}
			if cfg.Host == "" {
				cfg.Host = service.DefaultWebHost
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Dashboard: %s\n", state)
			if state == "running" {
				port := service.DefaultWebPort
				if cfg.Port != nil {
					port = effectivePort(*cfg.Port, true)
				}
				cfg.Port = &port
				fmt.Fprintf(cmd.OutOrStdout(), "Address: %s\n", serverAddress(cfg))
			}
			if cfg.PublicURL == "" {
				maybePrintHeadlessWebTip(cmd, cfg.Host)
			}
			return nil
		},
	}
}

func runWebForeground(cmd *cobra.Command, opts webOptions) (retErr error) {
	// After an update this process turns into the new program. Registered first, so that it
	// runs last: the lock and the database are released by then.
	var runNewProgram func() error
	defer func() {
		if retErr == nil && runNewProgram != nil {
			retErr = runNewProgram()
		}
	}()

	port, host, demoMode, cfgDir := opts.port, opts.host, opts.demoMode, opts.cfgDir
	if host == "" {
		host = service.DefaultWebHost
	}
	opts.host = host

	if err := os.MkdirAll(cfgDir, 0700); err != nil {
		return fmt.Errorf("create config dir %s: %w", cfgDir, err)
	}

	lockPath := filepath.Join(cfgDir, "web.lock")
	wLock, err := acquireFileLock(lockPath)
	if errors.Is(err, ErrAlreadyLocked) {
		if openRunningDashboard(cmd, opts, lockPath) {
			return nil
		}
		return fmt.Errorf("a dashboard already runs for %s. Stop it with Ctrl+C in its terminal, or with \"actr web stop\". For a second one use another --config-dir and --port", cfgDir)
	}
	if err != nil {
		return fmt.Errorf("acquire web lock (%s): %w", lockPath, err)
	}
	defer func() { _ = wLock.Release() }()
	// The address of an earlier run must not be read while this one starts.
	if err := wLock.f.Truncate(0); err != nil {
		return fmt.Errorf("empty web lock: %w", err)
	}
	showFirstKey(cmd, opts)

	webCfg, err := config.LoadWebYAMLConfig(cfgDir)
	if err != nil {
		return err
	}
	serverCfg := web.ServerConfig{
		Name:      webCfg.Name,
		PublicURL: opts.publicURL,
		AllowHTTP: opts.allowHTTP,
		Port:      port,
		Host:      host,
		ConfigDir: cfgDir,
		Version:   GetVersion(),
	}

	masker := engine.NewSecretMasker()

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if demoMode {
		cleanup, err := configureDemoWeb(cmd.Context(), &serverCfg, masker)
		if err != nil {
			return err
		}
		defer cleanup()
	} else {
		// 1. Monitor Client (EventSubscriber & MetricsProvider); it dials on the first request
		sockPath := filepath.Join(cfgDir, "daemon.sock")
		serverCfg.DaemonSocket = sockPath
		ownDaemon := monitor.NewClient(sockPath)
		mAdapter := &monitorClientAdapter{client: ownDaemon}
		serverCfg.EventSubscriber = mAdapter
		serverCfg.MetricsProvider = mAdapter
		serverCfg.UptimeProvider = mAdapter

		// 2. History RunStore
		dbPath := filepath.Join(cfgDir, "history.db")
		if store, err := history.NewSQLiteStore(dbPath); err == nil && store != nil {
			defer func() { _ = store.Close() }()
			serverCfg.RunStore = newHistoryRunStoreAdapter(store)
			serverCfg.Limits = newLimitsManager(cfgDir, store, ownDaemon)
		}
		serverCfg.Storage = newStorageManager(cfgDir, ownDaemon)
		serverCfg.Updates, runNewProgram = newUpdateManager(ctx, cfgDir, ownDaemon, stop)

		// 3. SecretManager & Masker
		if vProvider, err := resolveVaultForDir(cfgDir); err == nil && vProvider != nil {
			serverCfg.SecretManager = &vaultSecretManagerAdapter{provider: vProvider}
			if secList, err := vProvider.List(cmd.Context()); err == nil {
				for _, sec := range secList {
					if val, err := vProvider.Get(cmd.Context(), sec.Key); err == nil && val != "" {
						masker.AddMask(val)
					}
				}
			}
		}

		// 4. DaemonController
		serverCfg.DaemonController = &serviceDaemonController{}
	}
	serverCfg.RunnerEvents, _ = serverCfg.RunStore.(web.RunnerEventStore)
	serverCfg.Masker = masker

	srv := web.NewServer(serverCfg)
	if err := srv.Start(ctx); err != nil {
		return fmt.Errorf("failed to start web dashboard on port %d (choose another with --port): %w", port, err)
	}
	defer func() {
		_ = srv.Stop()
	}()

	actualPort := port
	if addr := srv.Addr(); addr != "" {
		if _, portStr, err := net.SplitHostPort(addr); err == nil {
			if p, err := strconv.Atoi(portStr); err == nil {
				actualPort = p
			}
		}
	}

	serverURL := fmt.Sprintf("http://%s", net.JoinHostPort(webDisplayHost(host), strconv.Itoa(actualPort)))
	if err := wLock.writeWebAddress(webAddress{URL: serverURL, PublicURL: opts.publicURL, Remote: isRemoteWeb(host, opts.publicURL)}); err != nil {
		logger.Warn("web: a second \"actr web\" cannot open this dashboard", "error", err)
	}
	fmt.Fprintf(cmd.OutOrStdout(), "🚀 actr web dashboard running at %s (PID %d)\n", serverURL, os.Getpid())
	warnUnencrypted(cmd.OutOrStdout(), opts)
	if os.Getenv("ACTR_DEV_PROXY_URL") != "" {
		fmt.Fprintln(cmd.OutOrStdout(), "🛠️  Development mode enabled (proxy ready)")
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Press Ctrl+C to stop")

	if !opts.noOpen && !opts.managed && !isHeadlessFunc() {
		go func() {
			select {
			case <-time.After(100 * time.Millisecond):
				_ = openBrowserFunc(cmp.Or(opts.publicURL, browserURL(cfgDir, serverURL, isRemoteWeb(host, opts.publicURL))))
			case <-ctx.Done():
			}
		}()
	}

	<-ctx.Done()
	fmt.Fprintln(cmd.OutOrStdout(), "\nShutting down web dashboard...")
	return srv.Stop()
}

// resolveVaultForDir initializes the vault provider for the specified config directory.
func resolveVaultForDir(cfgDir string) (vault.Provider, error) {
	var vaultCfg *config.VaultYAMLConfig
	for _, name := range []string{"config.yaml", "config.yml"} {
		p := filepath.Join(cfgDir, name)
		if _, err := os.Stat(p); err == nil {
			loaded, err := config.LoadYAMLConfig(p)
			if err != nil {
				return nil, fmt.Errorf("load config file %q: %w", p, err)
			}
			if loaded != nil && len(loaded.Vault.Providers) > 0 {
				vaultCfg = &loaded.Vault
			}
			break
		}
	}
	return vault.NewProviderFromConfig(vaultCfg, cfgDir)
}

// historyRunStoreAdapter adapts *history.SQLiteStore to satisfy web.RunStore.
type historyRunStoreAdapter struct {
	store    *history.SQLiteStore
	demoMode bool
}

var _ web.RunStore = (*historyRunStoreAdapter)(nil)
var _ web.TelemetryHistoryStore = (*historyRunStoreAdapter)(nil)
var _ web.RunStatusCounter = (*historyRunStoreAdapter)(nil)
var _ web.StepLogsTailer = (*historyRunStoreAdapter)(nil)
var _ web.StepLogsRanger = (*historyRunStoreAdapter)(nil)

func runSummaryToRecord(sm *monitor.RunSummary) *history.RunRecord {
	return &history.RunRecord{
		ID:          sm.ID,
		Name:        sm.Name,
		Workflow:    sm.Workflow,
		Repo:        sm.Repo,
		RepoAlias:   sm.RepoAlias,
		RepoURL:     sm.RepoURL,
		Owner:       sm.Owner,
		Status:      sm.Status,
		StartedAt:   sm.StartedAt,
		EndedAt:     sm.EndedAt,
		DurationSec: sm.DurationSec,
		Driver:      sm.Driver,
		MetricsSummary: monitor.RunMetricsSummary{
			PeakCPUPercent: sm.PeakCPUPercent,
			PeakRSSBytes:   sm.PeakRSSBytes,
		},
	}
}

func (a *historyRunStoreAdapter) CountRunsByStatus(ctx context.Context) (queued, running int, err error) {
	if a.store == nil {
		return 0, 0, nil
	}
	return a.store.CountRunsByStatusContext(ctx)
}

func (a *historyRunStoreAdapter) GetTelemetryHistory(ctx context.Context, runID string, limit int) ([]*monitor.TelemetrySample, error) {
	if a.store == nil {
		return []*monitor.TelemetrySample{}, nil
	}
	if runID != "" {
		return a.store.GetRunTelemetryContext(ctx, runID, limit)
	}
	return a.store.GetRecentTelemetryContext(ctx, limit)
}

func newHistoryRunStoreAdapter(store *history.SQLiteStore) *historyRunStoreAdapter {
	return &historyRunStoreAdapter{store: store}
}

func (a *historyRunStoreAdapter) GetRuns(ctx context.Context, limit, offset int, repo, status, q string) ([]*history.RunRecord, int, error) {
	return a.GetRunsEndedSince(ctx, limit, offset, repo, status, q, time.Time{})
}

func (a *historyRunStoreAdapter) GetRunsEndedSince(ctx context.Context, limit, offset int, repo, status, q string, endedSince time.Time) ([]*history.RunRecord, int, error) {
	slice, total, err := a.store.QueryRunsEndedSinceContext(ctx, limit, offset, repo, status, q, endedSince)
	if err != nil {
		return nil, 0, err
	}
	records := make([]*history.RunRecord, len(slice))
	for i, sm := range slice {
		records[i] = runSummaryToRecord(sm)
	}
	return records, total, nil
}

func (a *historyRunStoreAdapter) GetRun(ctx context.Context, id string) (*history.RunRecord, error) {
	return a.store.GetRunContext(ctx, id)
}

func (a *historyRunStoreAdapter) GetRunSteps(ctx context.Context, runID string) ([]*history.StepRecord, error) {
	run, err := a.store.GetRunContext(ctx, runID)
	if err != nil {
		return nil, err
	}
	if run != nil {
		return run.Steps, nil
	}
	return nil, nil
}

func (a *historyRunStoreAdapter) GetStepLogs(ctx context.Context, runID, stepID string) ([]string, error) {
	return a.store.GetStepLogsContext(ctx, runID, stepID)
}

func (a *historyRunStoreAdapter) GetStepLogsTail(ctx context.Context, runID, stepID string, maxLines int) ([]string, error) {
	return a.store.GetStepLogsTailContext(ctx, runID, stepID, maxLines)
}

func (a *historyRunStoreAdapter) GetStepLogsRange(ctx context.Context, runID, stepID string, offset, limit int) ([]string, int, error) {
	return a.store.GetStepLogsRangeContext(ctx, runID, stepID, offset, limit)
}

func (a *historyRunStoreAdapter) GetRunMetrics(ctx context.Context, runID string) ([]*monitor.TelemetrySample, error) {
	if a.store == nil {
		return nil, nil
	}
	samples, err := a.store.GetRunTelemetryContext(ctx, runID, 0)
	if err != nil || len(samples) > 0 || !a.demoMode {
		return samples, err
	}
	run, err := a.store.GetRunContext(ctx, runID)
	if err != nil || run == nil || !run.EndedAt.After(run.StartedAt) {
		return samples, err
	}
	if run.MetricsSummary.PeakCPUPercent == 0 && run.MetricsSummary.PeakRSSBytes == 0 {
		return samples, nil
	}
	return demoRunMetrics(run), nil
}

// vaultSecretManagerAdapter adapts vault.Provider to satisfy web.SecretManager.
type vaultSecretManagerAdapter struct {
	provider vault.Provider
}

var _ web.SecretManager = (*vaultSecretManagerAdapter)(nil)

func (a *vaultSecretManagerAdapter) ListSecrets(ctx context.Context) ([]vault.SecretMetadata, error) {
	return a.provider.List(ctx)
}

func (a *vaultSecretManagerAdapter) SetSecret(ctx context.Context, key, val, scope string) error {
	scope = strings.TrimSpace(scope)
	if scope != "" && scope != "global" {
		return fmt.Errorf("%w: %q", web.ErrUnsupportedSecretScope, scope)
	}
	return a.provider.Set(ctx, key, val)
}

func (a *vaultSecretManagerAdapter) DeleteSecret(ctx context.Context, key string) error {
	return a.provider.Delete(ctx, key)
}

// monitorClientAdapter adapts *monitor.Client to satisfy web.EventSubscriber and web.MetricsProvider.
type monitorClientAdapter struct {
	client *monitor.Client
}

var _ web.EventSubscriber = (*monitorClientAdapter)(nil)
var _ web.MetricsProvider = (*monitorClientAdapter)(nil)
var _ web.UptimeProvider = (*monitorClientAdapter)(nil)
var _ web.SnapshotProvider = (*monitorClientAdapter)(nil)

func (a *monitorClientAdapter) SubscribeEvents(ctx context.Context) (<-chan monitor.Event, func(), error) {
	if a.client == nil {
		return nil, nil, errors.New("monitor client is nil")
	}
	subCtx, cancel := context.WithCancel(ctx)
	events, errCh := a.client.StreamEvents(subCtx)
	if errCh != nil {
		go func() {
			for {
				select {
				case <-subCtx.Done():
					return
				case err, ok := <-errCh:
					if !ok {
						return
					}
					if err != nil {
						logger.Warn("web: monitor event stream error", "error", err)
					}
				}
			}
		}()
	}
	return events, cancel, nil
}

func (a *monitorClientAdapter) GetCurrentMetrics(ctx context.Context) (*monitor.RunnerMetrics, error) {
	if a.client == nil {
		return nil, errors.New("monitor client is nil")
	}
	snap, err := a.client.GetSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	if snap != nil && snap.Telemetry != nil {
		return snap.Telemetry, nil
	}
	return nil, nil
}

func (a *monitorClientAdapter) GetUptime(ctx context.Context) (int64, error) {
	if a.client == nil {
		return 0, errors.New("monitor client is nil")
	}
	snap, err := a.client.GetSnapshot(ctx)
	if err != nil {
		return 0, err
	}
	if snap == nil {
		return 0, nil
	}
	return snap.UptimeSeconds, nil
}

func (a *monitorClientAdapter) GetDaemonSnapshot(ctx context.Context) (*web.DaemonSnapshot, error) {
	if a.client == nil {
		return nil, errors.New("monitor client is nil")
	}
	snap, err := a.client.GetSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	if snap == nil {
		return &web.DaemonSnapshot{}, nil
	}
	out := &web.DaemonSnapshot{
		Metrics:       snap.Telemetry,
		UptimeSeconds: snap.UptimeSeconds,
		Version:       snap.Version,
	}
	if snap.SupervisorStatus != nil {
		out.GlobalMaxJobs = snap.SupervisorStatus.GlobalMaxJobs
	}
	return out, nil
}

// serviceDaemonController adapts internal/service to satisfy web.DaemonController.
type serviceDaemonController struct{}

var _ web.DaemonController = (*serviceDaemonController)(nil)

func (s *serviceDaemonController) Status() (string, error) {
	return service.Status()
}

func (s *serviceDaemonController) Start() error {
	return service.Start()
}

func (s *serviceDaemonController) Stop() error {
	return service.Stop()
}

// demoSecretItem holds a demo secret entry.
type demoSecretItem struct {
	Key   string
	Value string
	Scope string
}

// demoSecretManager satisfies web.SecretManager with mock secrets.
type demoSecretManager struct {
	mu      sync.Mutex
	secrets map[string]demoSecretItem
}

var _ web.SecretManager = (*demoSecretManager)(nil)

func newDemoSecretManager() *demoSecretManager {
	return &demoSecretManager{
		secrets: map[string]demoSecretItem{
			"GITHUB_TOKEN": {
				Key:   "GITHUB_TOKEN",
				Value: "demo_mock_github_pat_value_unredacted_01",
				Scope: "repo",
			},
			"DOCKER_PASSWORD": {
				Key:   "DOCKER_PASSWORD",
				Value: "demo_mock_docker_registry_access_pass_02",
				Scope: "global",
			},
			"NPM_TOKEN": {
				Key:   "NPM_TOKEN",
				Value: "demo_mock_npm_registry_publish_token_03",
				Scope: "global",
			},
			"SLACK_WEBHOOK_URL": {
				Key:   "SLACK_WEBHOOK_URL",
				Value: "https://hooks.slack.com/services/T00/B00/SECRET",
				Scope: "alerts",
			},
		},
	}
}

func (m *demoSecretManager) listSecretsInternal() []demoSecretItem {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []demoSecretItem
	for _, s := range m.secrets {
		list = append(list, s)
	}
	return list
}

func (m *demoSecretManager) ListSecrets(ctx context.Context) ([]vault.SecretMetadata, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var list []vault.SecretMetadata
	for _, s := range m.secrets {
		list = append(list, vault.SecretMetadata{
			Key:       s.Key,
			Provider:  "keychain",
			UpdatedAt: time.Now().Add(-2 * time.Hour).Format(time.RFC3339),
		})
	}
	return list, nil
}

func (m *demoSecretManager) SetSecret(ctx context.Context, key, val, scope string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secrets[key] = demoSecretItem{
		Key:   key,
		Value: val,
		Scope: scope,
	}
	return nil
}

func (m *demoSecretManager) DeleteSecret(ctx context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.secrets[key]; !ok {
		return vault.ErrSecretNotFound
	}
	delete(m.secrets, key)
	return nil
}
