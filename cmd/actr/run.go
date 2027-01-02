package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/driver"
	"github.com/adrijshikhar/actr/internal/driver/host"
	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/platform"
	"github.com/adrijshikhar/actr/internal/power"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/adrijshikhar/actr/internal/registration"
	"github.com/adrijshikhar/actr/internal/runnerlog"
	"github.com/adrijshikhar/actr/internal/supervisor"
	"github.com/adrijshikhar/actr/internal/telemetry"
	"github.com/adrijshikhar/actr/internal/vault"
	"github.com/spf13/cobra"
)

var runRegisterCmdFunc = func(cmd *cobra.Command, cfgDir ...string) error {
	regCmd := newRegisterCmd()
	if cmd.Context() != nil {
		regCmd.SetContext(cmd.Context())
	}
	dir := ""
	if len(cfgDir) > 0 && cfgDir[0] != "" {
		dir = cfgDir[0]
	} else if f := cmd.Flag("config-dir"); f != nil && f.Value.String() != "" {
		dir = f.Value.String()
	}
	if dir != "" {
		_ = regCmd.Flags().Set("config-dir", dir)
	}
	_ = regCmd.Flags().Set("prompt-service", "false")
	regCmd.SetIn(cmd.InOrStdin())
	regCmd.SetOut(cmd.OutOrStdout())
	regCmd.SetErr(cmd.ErrOrStderr())
	return regCmd.RunE(regCmd, nil)
}

func resolveConfigDir(dir string, explicitlySet bool) string {
	if explicitlySet && dir != "" {
		return dir
	}
	if env := os.Getenv("ACTR_CONFIG_DIR"); env != "" {
		return env
	}
	if env := os.Getenv("ACT_RUNNER_CONFIG_DIR"); env != "" {
		return env
	}
	if _, err := os.Stat(".runner"); err == nil {
		return "."
	}
	if _, err := os.Stat("config.yaml"); err == nil {
		return "."
	}
	if _, err := os.Stat("config.yml"); err == nil {
		return "."
	}
	if dir != "" {
		return dir
	}
	return config.DefaultConfigDir()
}

// purgeLegacyJSONRuns inspects runsDir for legacy DiskStore artifacts (index.json or subdirectories containing meta.json)
// and deletes the entire directory to remove stale mock runs.
func purgeLegacyJSONRuns(runsDir string) error {
	if runsDir == "" {
		return nil
	}
	info, err := os.Stat(runsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return nil
	}

	var legacyPurged bool

	indexPath := filepath.Join(runsDir, "index.json")
	if _, err := os.Stat(indexPath); err == nil {
		logger.Info("Removing legacy index.json", "path", indexPath)
		_ = os.Remove(indexPath)
		legacyPurged = true
	}

	entries, err := os.ReadDir(runsDir)
	if err == nil {
		for _, entry := range entries {
			if entry.IsDir() {
				metaPath := filepath.Join(runsDir, entry.Name(), "meta.json")
				if _, err := os.Stat(metaPath); err == nil {
					subDir := filepath.Join(runsDir, entry.Name())
					logger.Info("Removing legacy JSON run directory", "path", subDir)
					_ = os.RemoveAll(subDir)
					legacyPurged = true
				}
			}
		}
	}

	// Clean up runsDir only if legacy artifacts were removed and directory is now empty
	if legacyPurged {
		_ = os.Remove(runsDir)
	}

	return nil
}

func newRunCmd() *cobra.Command {
	var (
		onceFlag                  bool
		configDirFlag             string
		runsDirFlag               string
		traceFlag                 bool
		limitCPUFlag              string
		limitMemoryFlag           string
		limitPidsFlag             int
		driverFlag                string
		otelEndpointFlag          string
		otelProtocolFlag          string
		otelHeadersFlag           string
		pprofAddrFlag             string
		hostTelemetryIntervalFlag time.Duration
	)

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run the runner daemon and listen for jobs",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if traceFlag {
				logger.Init(true, cmd.ErrOrStderr())
			}

			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}

			cfgDir := resolveConfigDir(configDirFlag, cmd.Flags().Changed("config-dir"))

			if err := os.MkdirAll(cfgDir, 0700); err != nil {
				return fmt.Errorf("create config directory %s: %w", cfgDir, err)
			}
			lockPath := filepath.Join(cfgDir, "daemon.lock")
			dLock, err := acquireFileLock(lockPath)
			if err != nil {
				if errors.Is(err, ErrAlreadyLocked) {
					return fmt.Errorf("daemon is already running in %s (daemon.lock is held)", cfgDir)
				}
				return fmt.Errorf("acquire daemon lock: %w", err)
			}
			defer func() { _ = dLock.Release() }()

			// Purge legacy JSON runs directory if present
			if err := purgeLegacyJSONRuns(filepath.Join(cfgDir, "runs")); err != nil {
				logger.Warn("failed to purge legacy runs directory", "error", err)
			}
			if runsDirFlag != "" && runsDirFlag != filepath.Join(cfgDir, "runs") {
				if err := purgeLegacyJSONRuns(runsDirFlag); err != nil {
					logger.Warn("failed to purge custom legacy runs directory", "error", err)
				}
			}

			// Load YAML config if present (e.g. config.yaml or config.yml)
			var yamlCfg *config.RunnerYAMLConfig
			for _, name := range []string{"config.yaml", "config.yml"} {
				p := filepath.Join(cfgDir, name)
				if _, err := os.Stat(p); err == nil {
					loaded, err := config.LoadYAMLConfig(p)
					if err != nil {
						return fmt.Errorf("load config file %q: %w", p, err)
					}
					yamlCfg = loaded
					break
				}
			}

			ctxLimits := LimitsFromContext(ctx)
			limitsConfig, err := resolveLimits(cmd, yamlCfg, ctxLimits, limitCPUFlag, limitMemoryFlag, limitPidsFlag)
			if err != nil {
				return err
			}

			resolvedDriver, err := resolveDriver(cmd, yamlCfg, driverFlag)
			if err != nil {
				return err
			}

			if otelEndpointFlag != "" {
				_ = os.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", otelEndpointFlag)
			}
			if otelProtocolFlag != "" {
				_ = os.Setenv("OTEL_EXPORTER_OTLP_PROTOCOL", otelProtocolFlag)
			}
			if otelHeadersFlag != "" {
				_ = os.Setenv("OTEL_EXPORTER_OTLP_HEADERS", otelHeadersFlag)
			}

			if pprofAddrFlag != "" {
				_, stopPprof, pprofErr := startPprofServer(ctx, pprofAddrFlag)
				if pprofErr != nil {
					return fmt.Errorf("start pprof server: %w", pprofErr)
				}
				defer stopPprof()
			}

			// Initialize shared OpenTelemetry Manager (Traces & Metrics)
			otelMgr, otelErr := telemetry.NewManager(ctx, "actr")
			if otelErr != nil {
				logger.Warn("Failed to initialize OpenTelemetry", "error", otelErr)
			} else {
				defer func() {
					shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					defer cancel()
					if err := otelMgr.Shutdown(shutdownCtx); err != nil {
						logger.Debug("OpenTelemetry shutdown error", "error", err)
					}
				}()
			}

			// Check for multi-repo supervisor configuration (e.g. config.yaml with version: "1" and repos:)
			var multiRepoConfigPath string
			for _, name := range []string{"config.yaml", "config.yml"} {
				p := filepath.Join(cfgDir, name)
				if config.IsMultiRepoConfig(p) {
					multiRepoConfigPath = p
					break
				}
			}

			if multiRepoConfigPath != "" {
				supCfg, err := config.LoadSupervisorConfig(multiRepoConfigPath)
				if err != nil {
					return fmt.Errorf("load multi-repo supervisor config %q: %w", multiRepoConfigPath, err)
				}
				sockPath := filepath.Join(cfgDir, "daemon.sock")
				sup, err := supervisor.NewSupervisor(supCfg, sockPath)
				if err != nil {
					return fmt.Errorf("initialize supervisor: %w", err)
				}
				if otelMgr != nil {
					sup.WithTracer(otelMgr)
				}

				runnerEvents, closeHistory := startRunnerHistory(cfgDir, runsDirFlag, sup.MonitorServer(), supCfg.Global.Retention)
				defer closeHistory()
				sup.WithRunnerEvents(runnerEvents)

				telemetryCtx, cancelTelemetry := context.WithCancel(ctx)
				defer cancelTelemetry()
				if hostTelemetryIntervalFlag > 0 {
					startIdleHostTelemetry(telemetryCtx, sup.MonitorServer(), otelMgr, hostTelemetryIntervalFlag, cfgDir)
				}

				// Wire supervisor reload on monitor POST /reload
				if srv := sup.MonitorServer(); srv != nil {
					srv.WithReloadFunc(func() error {
						logger.Info("Reloading supervisor configuration", "path", multiRepoConfigPath)
						newCfg, err := config.LoadSupervisorConfig(multiRepoConfigPath)
						if err != nil {
							return err
						}
						return sup.Reload(newCfg)
					})
				}

				// SIGHUP listener for daemon configuration reload
				supCtx, supCancel := context.WithCancel(ctx)

				sigCh := make(chan os.Signal, 1)
				signal.Notify(sigCh, syscall.SIGHUP)
				defer signal.Stop(sigCh)

				var sighupWg sync.WaitGroup
				sighupWg.Add(1)
				go func() {
					defer sighupWg.Done()
					for {
						select {
						case <-supCtx.Done():
							return
						case <-sigCh:
							logger.Info("Received SIGHUP, reloading supervisor configuration...")
							newCfg, err := config.LoadSupervisorConfig(multiRepoConfigPath)
							if err != nil {
								logger.Error("Failed to reload supervisor config on SIGHUP", "error", err)
								continue
							}
							if err := sup.Reload(newCfg); err != nil {
								logger.Error("Supervisor reload failed on SIGHUP", "error", err)
							} else {
								logger.Info("Supervisor configuration reloaded successfully via SIGHUP")
							}
						}
					}
				}()
				defer func() {
					supCancel()
					sighupWg.Wait()
				}()

				return sup.Start(ctx)
			}

			runnerPath := filepath.Join(cfgDir, ".runner")
			if _, err := os.Stat(runnerPath); os.IsNotExist(err) {
				if isTerminalFunc(os.Stdin.Fd()) {
					reader := bufio.NewReader(cmd.InOrStdin())
					registerNow, promptErr := registration.PromptConfirm(
						reader,
						cmd.OutOrStdout(),
						"Runner is not configured yet. Would you like to register now?",
						true,
					)
					if promptErr != nil {
						return promptErr
					}
					if !registerNow {
						return fmt.Errorf("runner is not configured; run 'actr register' first")
					}
					if err := runRegisterCmdFunc(cmd, cfgDir); err != nil {
						return err
					}
				} else {
					return fmt.Errorf("runner is not configured; run 'actr register' first")
				}
			}

			cfg := ConfigFromContext(ctx)
			if cfg == nil {
				var err error
				cfg, err = config.LoadRunnerConfig(cfgDir)
				if err != nil {
					return fmt.Errorf("runner is not configured; run 'actr register' first: %w", err)
				}
			}

			creds, err := config.LoadCredentials(cfgDir)
			if err != nil {
				return fmt.Errorf("runner is not configured; run 'actr register' first: %w", err)
			}

			rsaPath := filepath.Join(cfgDir, ".credentials_rsaparams")
			rsaBytes, err := os.ReadFile(rsaPath)
			if err != nil {
				return fmt.Errorf("runner is not configured; run 'actr register' first: %w", err)
			}
			var rsaParams protocol.RSAParameters
			if err := json.Unmarshal(rsaBytes, &rsaParams); err != nil {
				return fmt.Errorf("unmarshal rsa parameters: %w", err)
			}
			privKey, err := protocol.ParseRSAPrivateKey(&rsaParams)
			if err != nil {
				return fmt.Errorf("parse rsa private key: %w", err)
			}

			dockerSocket := ""
			autoPull := true
			if yamlCfg != nil {
				dockerSocket = yamlCfg.Driver.Docker.Socket
				if yamlCfg.Driver.Docker.AutoPull != nil {
					autoPull = *yamlCfg.Driver.Docker.AutoPull
				}
			}

			dockerDrv, dockerErr := DetectDockerDriver(ctx, dockerSocket, autoPull)
			if dockerErr != nil {
				logger.Debug("Docker driver not available", "error", dockerErr)
			}

			if resolvedDriver == "docker" && dockerDrv == nil {
				if dockerErr != nil {
					return fmt.Errorf("docker execution required by --driver docker, but Docker daemon is unreachable: %w", dockerErr)
				}
				return fmt.Errorf("docker execution required by --driver docker, but Docker daemon is unreachable")
			}

			d := DriverFromContext(ctx)
			if d == nil {
				if resolvedDriver == "docker" && dockerDrv != nil {
					d = dockerDrv
				} else {
					d = host.NewDriver()
				}
			}

			brokerURL := cfg.ServerURL
			if cfg.UseV2Flow && cfg.ServerURLV2 != "" {
				brokerURL = cfg.ServerURLV2
			}

			httpClient := HTTPClientFromContext(ctx)
			brokerClient := BrokerClientFromContext(ctx)
			if brokerClient == nil {
				brokerClient = protocol.NewBrokerClient(httpClient, brokerURL, creds.AuthorizationURL, creds.ClientID, privKey).
					WithSessionStatePath(filepath.Join(cfgDir, ".session"))
			}

			runServiceClient := RunServiceClientFromContext(ctx)
			if runServiceClient == nil {
				runServiceClient = protocol.NewRunServiceClient(httpClient)
			}

			powerMgr := power.NewManager()
			defer func() {
				_ = powerMgr.Close()
			}()

			coord := CoordinatorFromContext(ctx)
			if coord == nil {
				var protoRunClient *protocol.RunServiceClient
				if rc, ok := runServiceClient.(*protocol.RunServiceClient); ok {
					protoRunClient = rc
				}
				alias := cfg.GitHubURL
				if alias != "" {
					alias = strings.TrimSuffix(alias, ".git")
					if idx := strings.LastIndex(alias, "/"); idx >= 0 {
						alias = alias[idx+1:]
					}
				}
				coord = engine.NewCoordinator(d, protoRunClient, cfg.WorkFolder).
					WithRunnerName(cfg.AgentName).
					WithRepoAlias(alias).
					WithRepositoryURL(cfg.GitHubURL).
					WithOutput(cmd.OutOrStdout(), cmd.ErrOrStderr())
			}
			configureCoordinator(coord, dockerDrv, limitsConfig, otelMgr, powerMgr, yamlCfg, cfgDir)

			monServer := monitor.NewServer(filepath.Join(cfgDir, "daemon.sock"), cfg.AgentName).WithVersion(GetVersion())
			var retentionCfg config.RetentionYAMLConfig
			if yamlCfg != nil {
				retentionCfg = yamlCfg.Retention
			}
			runnerEvents, closeHistory := startRunnerHistory(cfgDir, runsDirFlag, monServer, retentionCfg)
			defer closeHistory()

			telemetryCtx, cancelTelemetry := context.WithCancel(ctx)
			defer cancelTelemetry()
			if hostTelemetryIntervalFlag > 0 {
				startIdleHostTelemetry(telemetryCtx, monServer, otelMgr, hostTelemetryIntervalFlag, cfgDir)
			}

			var gate supervisor.Gate
			monServer.SetHolder(&gate)
			if err := monServer.Start(); err != nil {
				logger.Warn("failed to start monitor server, continuing without monitor", "error", err)
			} else {
				defer func() {
					if err := monServer.Stop(); err != nil {
						logger.Error("failed to stop monitor server", "error", err)
					}
				}()
				if setter, ok := coord.(interface{ SetMonitorServer(*monitor.Server) }); ok {
					setter.SetMonitorServer(monServer)
				}
			}

			if err := brokerClient.CreateSession(ctx, cfg.AgentName, cfg.AgentID, cfg.PoolID); err != nil {
				if ctx.Err() == nil {
					runnerEvents.ConnectionError(cfg.AgentName, err)
				}
				return fmt.Errorf("create broker session: %w", err)
			}
			runnerEvents.Connected(cfg.AgentName)
			sessionActive := true
			defer func() {
				cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
				defer cancel()
				if err := brokerClient.DeleteSession(cleanupCtx); err != nil {
					logger.Error("failed to delete broker session", "error", err)
				}
			}()

			jobCtx, interruptJob := engine.WithDaemonJobContext(ctx)
			stopInterrupt := context.AfterFunc(ctx, func() { interruptJob(engine.ErrDaemonShutdown) })
			defer stopInterrupt()
			defer interruptJob(nil)

			fmt.Fprintln(cmd.OutOrStdout(), "Listening for Jobs")
			logger.Info("Listening for Jobs")

			// GitHub Actions broker requires runner protocol compatibility version (3.0.0),
			// not the internal application semver.
			runnerVersion := "3.0.0"
			osName := platform.RunnerOS()
			archName := platform.RunnerArch()

			token := creds.IDToken
			if bt, ok := brokerClient.(interface{ Token() string }); ok {
				if t := bt.Token(); t != "" {
					token = t
				}
			}

			var maintenance maintenanceSchedule
			for {
				select {
				case <-ctx.Done():
					logger.Info("shutting down runner daemon")
					return nil
				default:
				}

				// No job runs and no poll waits here, so the clean-up needs no hold.
				if maintenance.due(time.Now()) {
					// RunMaintenance logs its errors; none of them ends the daemon.
					_ = supervisor.RunMaintenance(ctx, cfgDir, nil)
				}

				if err := enterPoll(ctx, &gate); err != nil {
					logger.Info("shutting down runner daemon")
					return nil
				}
				msg, err := brokerClient.GetMessage(ctx, runnerVersion, osName, archName)
				gate.Leave(err == nil && isJobMessage(msg))
				if err != nil {
					if ctx.Err() != nil {
						logger.Info("shutting down runner daemon")
						return nil
					}
					if protocol.IsSessionInvalidError(err) {
						if sessionActive {
							logger.Warn("broker session invalidated; recreating broker session", "agentName", cfg.AgentName)
							runnerEvents.SessionClosed(cfg.AgentName)
							sessionActive = false
						}
						if sessErr := brokerClient.CreateSession(ctx, cfg.AgentName, cfg.AgentID, cfg.PoolID); sessErr != nil {
							logger.Error("failed to recreate broker session", "error", sessErr)
							runnerEvents.ConnectionError(cfg.AgentName, sessErr)
							select {
							case <-ctx.Done():
								return nil
							case <-time.After(2 * time.Second):
							}
						} else {
							runnerEvents.Connected(cfg.AgentName)
							sessionActive = true
							if bt, ok := brokerClient.(interface{ Token() string }); ok {
								if t := bt.Token(); t != "" {
									token = t
								}
							}
						}
						continue
					}
					logger.Error("failed to get message", "error", err)
					runnerEvents.ConnectionError(cfg.AgentName, err)
					select {
					case <-ctx.Done():
						return nil
					case <-time.After(1 * time.Second):
					}
					continue
				}

				if msg == nil {
					continue
				}

				if !isJobMessage(msg) {
					logger.Debug("ignoring non-job message", "type", msg.MessageType, "id", msg.MessageID)
					continue
				}

				logger.Info("received job request message", "type", msg.MessageType, "id", msg.MessageID)

				var reqRef protocol.JobRequestReference
				if msg.Body != "" {
					if err := json.Unmarshal([]byte(msg.Body), &reqRef); err != nil {
						logger.Warn("failed to parse job request reference from body", "error", err)
					}
				}
				if reqRef.RunnerRequestID == "" {
					reqRef.RunnerRequestID = strconv.FormatInt(msg.MessageID, 10)
				}

				if err := brokerClient.AcknowledgeMessage(ctx, reqRef.RunnerRequestID); err != nil {
					logger.Error("failed to acknowledge message", "error", err)
					runnerEvents.JobError(cfg.AgentName, err)
				}

				runServiceURL := reqRef.RunServiceURL
				if runServiceURL == "" {
					runServiceURL = cfg.ServerURL
				}

				if bt, ok := brokerClient.(interface{ Token() string }); ok {
					if t := bt.Token(); t != "" {
						token = t
					}
				}

				if ctx.Err() != nil {
					return nil
				}
				executed, jobErr := executeSingleTenantJob(
					jobCtx,
					powerMgr,
					runServiceClient,
					coord,
					runServiceURL,
					reqRef,
					token,
					onceFlag,
					runnerEvents,
					cfg.AgentName,
				)
				gate.Finish()
				maintenance.jobDone()
				if ctx.Err() != nil {
					return nil
				}
				if jobErr != nil {
					return jobErr
				}
				if !executed {
					continue
				}
				if onceFlag {
					logger.Info("once flag set; exiting after single job execution")
					return nil
				}
			}
		},
	}

	cmd.Flags().BoolVar(&onceFlag, "once", false, "run a single job and exit cleanly")
	cmd.Flags().StringVar(&configDirFlag, "config-dir", config.DefaultConfigDir(), "path to directory containing runner configuration and credentials")
	cmd.Flags().StringVar(&runsDirFlag, "runs-dir", "", "path to runs history directory (defaults to <config-dir>/runs)")
	cmd.Flags().BoolVar(&traceFlag, "trace", false, "enable verbose trace logging")
	cmd.Flags().StringVar(&limitCPUFlag, "limit-cpu", "", "max CPU quota (e.g. 2.0, 500m)")
	cmd.Flags().StringVar(&limitMemoryFlag, "limit-memory", "", "max memory (e.g. 4GiB, 512MB)")
	cmd.Flags().IntVar(&limitPidsFlag, "limit-pids", 0, "max process/thread count")
	cmd.Flags().StringVar(&driverFlag, "driver", "", "default driver (host or docker)")
	cmd.Flags().StringVar(&otelEndpointFlag, "otel-endpoint", "", "OpenTelemetry OTLP exporter endpoint (e.g. http://localhost:4318, for InfluxDB / Prometheus / Datadog)")
	cmd.Flags().StringVar(&otelProtocolFlag, "otel-protocol", "", "OpenTelemetry OTLP protocol (grpc or http/protobuf)")
	cmd.Flags().StringVar(&otelHeadersFlag, "otel-headers", "", "OpenTelemetry OTLP exporter headers (e.g. Authorization=Token <token>)")
	cmd.Flags().StringVar(&pprofAddrFlag, "pprof-addr", "", "optional net/http/pprof listen address (e.g. 127.0.0.1:6060; disabled when empty)")
	cmd.Flags().DurationVar(&hostTelemetryIntervalFlag, "host-telemetry-interval", 0, "optional interval for continuous host telemetry sampling (e.g. 30s; disabled when 0)")

	_ = cmd.MarkFlagDirname("config-dir")
	_ = cmd.MarkFlagDirname("runs-dir")

	return cmd
}

func isJobMessage(msg *protocol.BrokerMessage) bool {
	return msg != nil && (strings.EqualFold(msg.MessageType, "RunnerJobRequest") ||
		strings.EqualFold(msg.MessageType, "PipelineAgentJobRequest"))
}

// enterPoll waits until no hold is in force, then counts the poll.
func enterPoll(ctx context.Context, gate *supervisor.Gate) error {
	for !gate.TryEnter() {
		if err := gate.Wait(ctx); err != nil {
			return err
		}
	}
	return nil
}

func executeSingleTenantJob(
	ctx context.Context,
	powerMgr *power.Manager,
	runServiceClient RunServiceClient,
	coord JobCoordinator,
	runServiceURL string,
	reqRef protocol.JobRequestReference,
	token string,
	onceFlag bool,
	events *runnerlog.Recorder,
	runnerName string,
) (bool, error) {
	releaseSleep := powerMgr.Acquire()
	defer releaseSleep()

	jobSpec, err := runServiceClient.AcquireJob(ctx, runServiceURL, reqRef.RunnerRequestID, reqRef.BillingOwnerID, token)
	if err != nil {
		logger.Error("failed to acquire job", "error", err)
		events.JobError(runnerName, err)
		if onceFlag {
			return false, fmt.Errorf("acquire job: %w", err)
		}
		return false, nil
	}

	if jobSpec == nil {
		err := fmt.Errorf("acquire job returned nil specification")
		logger.Error(err.Error())
		events.JobError(runnerName, err)
		if onceFlag {
			return false, err
		}
		return false, nil
	}
	logger.Info("acquired job", "jobId", jobSpec.JobID, "jobName", jobSpec.JobName)

	// Never fall back to the runner's broker auth token for job step execution.
	// Coordinator keeps the passed token strictly on the control plane (lease renewal
	// and log masking) while reading step env credentials solely from jobSpec.
	controlToken := engine.ResolveControlToken(jobSpec, token)

	finishEvent := events.Job(runnerName, jobSpec, token)
	completeReq, execErr := coord.ExecuteJob(ctx, jobSpec, runServiceURL, controlToken)
	finishEvent(completeReq)
	if execErr != nil {
		logger.Error("job execution encountered error", "error", execErr)
	}

	if completeReq == nil {
		completeReq = &protocol.CompleteJobRequest{
			PlanID:      jobSpec.PlanID,
			JobID:       jobSpec.JobID,
			Conclusion:  "failure",
			Outputs:     map[string]string{},
			StepResults: []protocol.StepResult{},
		}
	}

	if completeReq != nil {
		completeCtx, cancel := engine.JobCompletionContext(ctx)
		if completeErr := runServiceClient.CompleteJob(completeCtx, runServiceURL, controlToken, completeReq); completeErr != nil {
			logger.Error("failed to report job completion", "error", completeErr)
			if execErr == nil {
				execErr = fmt.Errorf("complete job: %w", completeErr)
			}
		}
		cancel()
	}

	return true, execErr
}

func resolveHistoryDBPath(cfgDir, runsDirFlag string) string {
	if runsDirFlag == "" {
		return filepath.Join(cfgDir, "history.db")
	}
	if strings.HasSuffix(runsDirFlag, ".db") {
		return runsDirFlag
	}
	return filepath.Join(runsDirFlag, "history.db")
}

func configureCoordinator(
	coord JobCoordinator,
	dockerDrv driver.Driver,
	limitsConfig *config.LimitsConfig,
	otelMgr *telemetry.Manager,
	powerMgr *power.Manager,
	yamlCfg *config.RunnerYAMLConfig,
	cfgDir string,
) {
	if c, ok := coord.(*engine.Coordinator); ok {
		if dockerDrv != nil {
			c.WithDockerDriver(dockerDrv)
		}
		if limitsConfig != nil {
			c.WithLimits(limitsConfig)
		}
		if otelMgr != nil {
			c.WithTracer(otelMgr)
		}
		c.WithPowerManager(powerMgr)
		var vCfg *config.VaultYAMLConfig
		if yamlCfg != nil {
			vCfg = &yamlCfg.Vault
		}
		if vaultProv, err := vault.NewProviderFromConfig(vCfg, cfgDir); err != nil {
			logger.Error("Failed to initialize vault provider from config", "error", err)
		} else if vaultProv != nil {
			c.WithVault(vaultProv)
		}
		c.WithCacheConfig(func() (config.ResolvedCacheConfig, error) { return config.LoadCacheConfig(cfgDir) })
		return
	}
	type limitsSetter interface {
		SetLimits(*config.LimitsConfig)
	}
	type dockerDriverSetter interface {
		SetDockerDriver(driver.Driver)
	}
	if s, ok := coord.(limitsSetter); ok && limitsConfig != nil {
		s.SetLimits(limitsConfig)
	}
	if s, ok := coord.(dockerDriverSetter); ok && dockerDrv != nil {
		s.SetDockerDriver(dockerDrv)
	}
}

func resolveLimits(cmd *cobra.Command, yamlCfg *config.RunnerYAMLConfig, ctxLimits *config.LimitsConfig, cpuFlag, memoryFlag string, pidsFlag int) (*config.LimitsConfig, error) {
	var cpu float64
	var cpuSet bool

	if cmd.Flags().Changed("limit-cpu") {
		val, err := config.ParseCPU(cpuFlag)
		if err != nil {
			return nil, fmt.Errorf("invalid --limit-cpu: %w", err)
		}
		cpu = val
		cpuSet = true
	} else if env := os.Getenv("ACTR_LIMIT_CPU"); env != "" {
		val, err := config.ParseCPU(env)
		if err != nil {
			return nil, fmt.Errorf("invalid ACTR_LIMIT_CPU: %w", err)
		}
		cpu = val
		cpuSet = true
	} else if ctxLimits != nil && ctxLimits.CPU > 0 {
		cpu = ctxLimits.CPU
		cpuSet = true
	} else if yamlCfg != nil && strings.TrimSpace(yamlCfg.Limits.CPU) != "" {
		val, err := config.ParseCPU(yamlCfg.Limits.CPU)
		if err != nil {
			return nil, fmt.Errorf("invalid limits.cpu in config: %w", err)
		}
		cpu = val
		cpuSet = true
	}

	var mem int64
	var memSet bool

	if cmd.Flags().Changed("limit-memory") {
		val, err := config.ParseMemory(memoryFlag)
		if err != nil {
			return nil, fmt.Errorf("invalid --limit-memory: %w", err)
		}
		mem = val
		memSet = true
	} else if env := os.Getenv("ACTR_LIMIT_MEMORY"); env != "" {
		val, err := config.ParseMemory(env)
		if err != nil {
			return nil, fmt.Errorf("invalid ACTR_LIMIT_MEMORY: %w", err)
		}
		mem = val
		memSet = true
	} else if ctxLimits != nil && ctxLimits.Memory > 0 {
		mem = ctxLimits.Memory
		memSet = true
	} else if yamlCfg != nil && strings.TrimSpace(yamlCfg.Limits.Memory) != "" {
		val, err := config.ParseMemory(yamlCfg.Limits.Memory)
		if err != nil {
			return nil, fmt.Errorf("invalid limits.memory in config: %w", err)
		}
		mem = val
		memSet = true
	}

	var pids int64
	var pidsSet bool

	if cmd.Flags().Changed("limit-pids") {
		if pidsFlag < 0 {
			return nil, fmt.Errorf("invalid --limit-pids: cannot be negative (%d)", pidsFlag)
		}
		pids = int64(pidsFlag)
		pidsSet = true
	} else if env := os.Getenv("ACTR_LIMIT_PIDS"); env != "" {
		val, err := strconv.ParseInt(env, 10, 64)
		if err != nil || val < 0 {
			return nil, fmt.Errorf("invalid ACTR_LIMIT_PIDS %q: must be non-negative integer", env)
		}
		pids = val
		pidsSet = true
	} else if ctxLimits != nil && ctxLimits.Pids > 0 {
		pids = ctxLimits.Pids
		pidsSet = true
	} else if yamlCfg != nil && yamlCfg.Limits.Pids > 0 {
		pids = yamlCfg.Limits.Pids
		pidsSet = true
	}

	var timeout time.Duration
	if ctxLimits != nil && ctxLimits.Timeout > 0 {
		timeout = ctxLimits.Timeout
	} else if yamlCfg != nil && strings.TrimSpace(yamlCfg.Limits.Timeout) != "" {
		t, err := time.ParseDuration(yamlCfg.Limits.Timeout)
		if err != nil {
			return nil, fmt.Errorf("invalid limits.timeout in config: %w", err)
		}
		timeout = t
	}

	if cpuSet || memSet || pidsSet || timeout > 0 {
		return &config.LimitsConfig{
			CPU:     cpu,
			Memory:  mem,
			Pids:    pids,
			Timeout: timeout,
		}, nil
	}
	return nil, nil
}

func resolveDriver(cmd *cobra.Command, yamlCfg *config.RunnerYAMLConfig, driverFlag string) (string, error) {
	val := "host"
	if cmd.Flags().Changed("driver") {
		val = driverFlag
	} else if env := os.Getenv("ACTR_DRIVER"); env != "" {
		val = env
	} else if yamlCfg != nil && strings.TrimSpace(yamlCfg.Driver.Default) != "" {
		val = yamlCfg.Driver.Default
	}

	cleaned := strings.ToLower(strings.TrimSpace(val))
	if cleaned != "host" && cleaned != "docker" {
		return "", fmt.Errorf("invalid driver %q: must be \"host\" or \"docker\"", val)
	}
	return cleaned, nil
}
