package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/demo"
	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/platform"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/vault"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/spf13/cobra"
)

var (
	webInstallFunc         = service.InstallWeb
	webUninstallFunc       = service.UninstallWeb
	webStatusFunc          = service.StatusWeb
	webStartFunc           = service.StartWeb
	webStopFunc            = service.StopWeb
	startWebBackgroundFunc = startWebBackground
)

type webPIDInfo struct {
	PID       int       `json:"pid"`
	Port      int       `json:"port"`
	Host      string    `json:"host,omitempty"`
	Managed   bool      `json:"managed,omitempty"`
	StartedAt time.Time `json:"started_at"`
}

func resolveDefaultPort() int {
	if envPort := os.Getenv("ACTR_WEB_PORT"); envPort != "" {
		if p, err := strconv.Atoi(envPort); err == nil && p > 0 && p <= 65535 {
			return p
		}
	}
	return service.DefaultWebPort
}

func webPIDPath(cfgDir string) string {
	return filepath.Join(cfgDir, "web.pid")
}

func webLogPath(cfgDir string) string {
	return filepath.Join(cfgDir, "web.log")
}

func readWebPID(cfgDir string) (*webPIDInfo, error) {
	data, err := os.ReadFile(webPIDPath(cfgDir))
	if err != nil {
		return nil, err
	}
	var info webPIDInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

func writeWebPID(cfgDir string, pid, port int) error {
	return writeWebPIDWithHost(cfgDir, pid, port, "")
}

func writeWebPIDWithHost(cfgDir string, pid, port int, host string) error {
	return writeWebPIDInfo(cfgDir, webPIDInfo{
		PID:       pid,
		Port:      port,
		Host:      host,
		StartedAt: time.Now().UTC(),
	})
}

func writeWebPIDInfo(cfgDir string, info webPIDInfo) error {
	if info.StartedAt.IsZero() {
		info.StartedAt = time.Now().UTC()
	}
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(cfgDir, 0700); err != nil {
		return err
	}
	return os.WriteFile(webPIDPath(cfgDir), data, 0600)
}

func removeOwnWebPID(cfgDir string) error {
	info, err := readWebPID(cfgDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info != nil && info.PID != os.Getpid() {
		return nil
	}
	return removeWebPID(cfgDir)
}

func removeWebPID(cfgDir string) error {
	err := os.Remove(webPIDPath(cfgDir))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func resolveDefaultHost() string {
	if envHost := strings.TrimSpace(os.Getenv("ACTR_WEB_HOST")); envHost != "" {
		return envHost
	}
	return service.DefaultWebHost
}

func resolveDefaultWebToken() string {
	return strings.TrimSpace(os.Getenv("ACTR_WEB_TOKEN"))
}

func resolveDefaultSecureCookie() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("ACTR_WEB_SECURE_COOKIE")))
	return v == "1" || v == "true" || v == "yes"
}

func resolveDefaultNoOpen() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("ACTR_WEB_NO_OPEN")))
	return v == "1" || v == "true" || v == "yes"
}

// applyWebYAMLDefaults loads global.web from config.yaml/config.yml and applies
// any settings whose corresponding CLI flags were not explicitly set.
// Port 0 is allowed here for dynamic port assignment during ordinary startup;
// managed OS services normalize port 0 to service.DefaultWebPort (18490).
func applyWebYAMLDefaults(cmd *cobra.Command, cfgDir string, port *int, host, authToken *string, secureCookie, noOpen *bool) error {
	yamlCfg, err := config.LoadWebYAMLConfig(cfgDir)
	if err != nil {
		return err
	}
	if port != nil && !cmd.Flags().Changed("port") && yamlCfg.Port != nil {
		*port = *yamlCfg.Port
	}
	if port != nil && (*port < 0 || *port > 65535) {
		return fmt.Errorf("invalid port %d: port must be between 0 and 65535", *port)
	}
	if host != nil && !cmd.Flags().Changed("host") && strings.TrimSpace(yamlCfg.Host) != "" {
		*host = strings.TrimSpace(yamlCfg.Host)
	}
	if authToken != nil && !cmd.Flags().Changed("auth-token") && strings.TrimSpace(yamlCfg.AuthToken) != "" {
		*authToken = strings.TrimSpace(yamlCfg.AuthToken)
	}
	if secureCookie != nil && !cmd.Flags().Changed("secure-cookie") && yamlCfg.SecureCookie != nil {
		*secureCookie = *yamlCfg.SecureCookie
	}
	if noOpen != nil && !cmd.Flags().Changed("no-open") && yamlCfg.NoOpen != nil {
		*noOpen = *yamlCfg.NoOpen
	}
	return nil
}

// resolveWebAuthToken returns the configured token, or generates a 32-byte random hex token
// when binding to a non-loopback address so an unauthenticated dashboard is never exposed.
func resolveWebAuthToken(host, token string) (resolved string, generated bool, err error) {
	if strings.TrimSpace(token) != "" {
		return strings.TrimSpace(token), false, nil
	}
	if isLoopbackHost(host) {
		return "", false, nil
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", false, fmt.Errorf("generate web auth token: %w", err)
	}
	return hex.EncodeToString(buf), true, nil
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

func checkServerHealth(port int) bool {
	return checkServerHealthWithAuth(service.DefaultWebHost, port, "")
}

func checkServerHealthWithAuth(host string, port int, token string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	target := net.JoinHostPort(webDisplayHost(host), strconv.Itoa(port))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://%s/api/health", target), nil)
	if err != nil {
		return false
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode == http.StatusOK
}

type webStartOptions struct {
	port         int
	host         string
	authToken    string
	secureCookie bool
	devMode      bool
	noOpen       bool
	demoMode     bool
	managed      bool
	cfgDir       string
	sockPath     string
}

func configureWebStartCmd(cmd *cobra.Command) {
	var (
		port          int
		host          string
		authToken     string
		secureCookie  bool
		devMode       bool
		noOpen        bool
		foreground    bool
		demoMode      bool
		managed       bool
		configDirFlag string
		sockPath      string
	)

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		cfgDir := resolveConfigDir(configDirFlag, cmd.Flags().Changed("config-dir"))
		if err := applyWebYAMLDefaults(cmd, cfgDir, &port, &host, &authToken, &secureCookie, &noOpen); err != nil {
			return err
		}
		if !foreground && cmd.Name() == "start" &&
			!managed &&
			!cmd.Flags().Changed("config-dir") &&
			!cmd.Flags().Changed("port") &&
			!cmd.Flags().Changed("host") &&
			!cmd.Flags().Changed("auth-token") &&
			!cmd.Flags().Changed("secure-cookie") &&
			!cmd.Flags().Changed("no-open") &&
			!cmd.Flags().Changed("dev") &&
			!cmd.Flags().Changed("demo") &&
			!cmd.Flags().Changed("sock") {
			if info, pidErr := readWebPID(cfgDir); pidErr != nil || info == nil || !isProcessAlive(info.PID) {
				svcStatus, svcErr := webStatusFunc()
				if svcErr != nil {
					if !errors.Is(svcErr, service.ErrUnsupportedOS) {
						return fmt.Errorf("check web service status: %w", svcErr)
					}
				} else if svcStatus == "installed/stopped" || svcStatus == "running" {
					if svcStatus == "running" {
						fmt.Fprintln(cmd.OutOrStdout(), "🚀 actr web dashboard service is already running")
						return nil
					}
					if pidErr == nil {
						_ = removeWebPID(cfgDir)
					}
					if err := webStartFunc(); err != nil {
						return fmt.Errorf("start web service: %w", err)
					}
					fmt.Fprintln(cmd.OutOrStdout(), "🚀 actr web dashboard service started")
					return nil
				}
			}
		}
		opts := webStartOptions{
			port:         port,
			host:         host,
			authToken:    authToken,
			secureCookie: secureCookie,
			devMode:      devMode,
			noOpen:       noOpen,
			demoMode:     demoMode,
			managed:      managed,
			cfgDir:       cfgDir,
			sockPath:     sockPath,
		}
		if foreground {
			return runWebForeground(cmd, opts)
		}
		return startWebBackgroundFunc(cmd, opts)
	}

	cmd.Flags().IntVarP(&port, "port", "p", resolveDefaultPort(), fmt.Sprintf("port to listen on (default %d or ACTR_WEB_PORT)", service.DefaultWebPort))
	cmd.Flags().StringVar(&host, "host", resolveDefaultHost(), fmt.Sprintf("host/interface to bind on (default %s or ACTR_WEB_HOST)", service.DefaultWebHost))
	cmd.Flags().StringVar(&authToken, "auth-token", resolveDefaultWebToken(), "bearer token for API authentication (env ACTR_WEB_TOKEN; auto-generated for non-loopback --host)")
	cmd.Flags().BoolVar(&secureCookie, "secure-cookie", resolveDefaultSecureCookie(), "set Secure flag on auth cookie (env ACTR_WEB_SECURE_COOKIE; enable behind TLS-terminating reverse proxies)")
	cmd.Flags().BoolVar(&devMode, "dev", false, "run in development proxy mode")
	cmd.Flags().BoolVar(&noOpen, "no-open", resolveDefaultNoOpen(), "do not open browser automatically (env ACTR_WEB_NO_OPEN)")
	cmd.Flags().BoolVarP(&foreground, "foreground", "f", false, "run in foreground attached to terminal")
	cmd.Flags().BoolVar(&demoMode, "demo", false, "run web dashboard with simulated live workflow execution and telemetry")
	cmd.Flags().BoolVar(&managed, "managed", false, "internal: mark process as managed by an OS service")
	_ = cmd.Flags().MarkHidden("managed")
	cmd.Flags().StringVar(&configDirFlag, "config-dir", config.DefaultConfigDir(), "path to directory containing runner configuration and daemon socket")
	cmd.Flags().StringVar(&sockPath, "sock", "", "path to daemon unix socket")

	_ = cmd.MarkFlagDirname("config-dir")
	_ = cmd.MarkFlagFilename("sock")
}

func newWebCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "web [flags]",
		Short: "Start and manage the actr web dashboard",
		Long: `Start the actr web dashboard HTTP server with REST APIs, live telemetry, and embedded UI.

By default, "actr web" runs as a background process and returns to your shell immediately.
To view or control the server, use:
  actr web status
  actr web stop
  actr web install
  actr web uninstall

Examples:
  actr web
  actr web --demo
  actr web --no-open
  actr web --port 18490
  actr web --host 0.0.0.0 --no-open
  actr web --foreground`,
	}

	configureWebStartCmd(cmd)

	cmd.AddCommand(
		newWebStartCmd(),
		newWebStopCmd(),
		newWebStatusCmd(),
		newWebInstallCmd(),
		newWebUninstallCmd(),
	)

	return cmd
}

func newWebInstallCmd() *cobra.Command {
	var (
		binPath       string
		configDirFlag string
		host          string
		port          int
		secureCookie  bool
		noOpen        bool
	)

	cmd := &cobra.Command{
		Use:   "install [flags]",
		Short: "Install the actr web dashboard as a native OS service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cfgDir := resolveConfigDir(configDirFlag, cmd.Flags().Changed("config-dir"))
			if err := applyWebYAMLDefaults(cmd, cfgDir, &port, &host, nil, &secureCookie, &noOpen); err != nil {
				return err
			}
			opts := service.WebOptions{
				Host:         host,
				Port:         port,
				SecureCookie: secureCookie,
				NoOpen:       noOpen,
			}
			if err := webInstallFunc(binPath, cfgDir, opts); err != nil {
				return fmt.Errorf("install web service: %w", err)
			}
			fmt.Fprintln(cmd.OutOrStdout(), "Web service installed successfully")
			return nil
		},
	}

	cmd.Flags().StringVar(&binPath, "bin", "", "Path to actr binary (defaults to current executable)")
	cmd.Flags().StringVar(&configDirFlag, "config-dir", config.DefaultConfigDir(), "path to directory containing runner configuration and daemon socket")
	cmd.Flags().StringVar(&host, "host", resolveDefaultHost(), fmt.Sprintf("host/interface to bind on (default %s or ACTR_WEB_HOST)", service.DefaultWebHost))
	cmd.Flags().IntVarP(&port, "port", "p", resolveDefaultPort(), fmt.Sprintf("port to listen on (default %d or ACTR_WEB_PORT)", service.DefaultWebPort))
	cmd.Flags().BoolVar(&secureCookie, "secure-cookie", resolveDefaultSecureCookie(), "set Secure flag on auth cookie (env ACTR_WEB_SECURE_COOKIE)")
	cmd.Flags().BoolVar(&noOpen, "no-open", resolveDefaultNoOpen(), "do not open browser automatically (env ACTR_WEB_NO_OPEN)")
	_ = cmd.MarkFlagFilename("bin")
	_ = cmd.MarkFlagDirname("config-dir")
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

func newWebStartCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "start [flags]",
		Short: "Start the actr web dashboard server",
	}
	configureWebStartCmd(cmd)
	return cmd
}

func isManagedWebServiceRunning() (bool, error) {
	svcStatus, svcErr := webStatusFunc()
	if svcErr != nil {
		if errors.Is(svcErr, service.ErrUnsupportedOS) {
			return false, nil
		}
		return false, fmt.Errorf("check web service status: %w", svcErr)
	}
	return svcStatus == "running", nil
}

func stopManagedWebService(cmd *cobra.Command, cfgDir string) error {
	if err := webStopFunc(); err != nil {
		return fmt.Errorf("stop web service: %w", err)
	}
	_ = removeWebPID(cfgDir)
	fmt.Fprintln(cmd.OutOrStdout(), "🛑 actr web dashboard service stopped")
	return nil
}

func newWebStopCmd() *cobra.Command {
	var configDirFlag string

	cmd := &cobra.Command{
		Use:   "stop",
		Short: "Stop the background actr web dashboard server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			configDirChanged := cmd.Flags().Changed("config-dir")
			cfgDir := resolveConfigDir(configDirFlag, configDirChanged)
			if !configDirChanged {
				running, err := isManagedWebServiceRunning()
				if err != nil {
					return err
				}
				if running {
					return stopManagedWebService(cmd, cfgDir)
				}
			}
			info, err := readWebPID(cfgDir)
			if err == nil && isProcessAlive(info.PID) {
				if configDirChanged && info.Managed {
					return fmt.Errorf("dashboard in %s is managed by the OS service; run 'actr web stop' without --config-dir", cfgDir)
				}
				if err := terminateProcess(info.PID); err != nil {
					return fmt.Errorf("failed to terminate dashboard process (PID %d): %w", info.PID, err)
				}
				_ = removeWebPID(cfgDir)
				fmt.Fprintf(cmd.OutOrStdout(), "🛑 actr web dashboard stopped (PID %d)\n", info.PID)
				return nil
			}
			_ = removeWebPID(cfgDir)
			fmt.Fprintln(cmd.OutOrStdout(), "actr web dashboard is not running.")
			return nil //nolint:nilerr // Dashboard is already stopped, stopping is a no-op success
		},
	}

	cmd.Flags().StringVar(&configDirFlag, "config-dir", config.DefaultConfigDir(), "path to directory containing runner configuration and daemon socket")
	_ = cmd.MarkFlagDirname("config-dir")
	return cmd
}

func maybePrintHeadlessWebTip(cmd *cobra.Command, host string) {
	if isHeadlessFunc() && isTerminalFunc(os.Stdout.Fd()) && isLoopbackHost(host) {
		fmt.Fprintln(cmd.ErrOrStderr(), "Tip: Headless host detected; use --host 0.0.0.0 --no-open (or set global.web in config.yaml) for remote access.")
	}
}

func newWebStatusCmd() *cobra.Command {
	var (
		configDirFlag string
		hostFlag      string
	)

	cmd := &cobra.Command{
		Use:   "status",
		Short: "Check the running status of the actr web dashboard",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			configDirChanged := cmd.Flags().Changed("config-dir")
			cfgDir := resolveConfigDir(configDirFlag, configDirChanged)
			yamlCfg, err := config.LoadWebYAMLConfig(cfgDir)
			if err != nil {
				return err
			}

			info, pidErr := readWebPID(cfgDir)
			if pidErr == nil {
				if isProcessAlive(info.PID) {
					host := strings.TrimSpace(hostFlag)
					if host == "" {
						host = strings.TrimSpace(info.Host)
					}
					if host == "" {
						host = strings.TrimSpace(yamlCfg.Host)
					}
					if host == "" {
						host = resolveDefaultHost()
					}
					targetURL := fmt.Sprintf("http://%s", net.JoinHostPort(webDisplayHost(host), strconv.Itoa(info.Port)))
					if checkServerHealthWithAuth(host, info.Port, resolveDefaultWebToken()) {
						fmt.Fprintf(cmd.OutOrStdout(), "● actr web dashboard is running at %s (PID %d)\n", targetURL, info.PID)
					} else {
						fmt.Fprintf(cmd.OutOrStdout(), "▲ actr web dashboard process is running (PID %d) but unresponsive at %s\n", info.PID, targetURL)
					}
					maybePrintHeadlessWebTip(cmd, host)
					return nil
				}
				// Stale PID file: process is dead
				_ = removeWebPID(cfgDir)
			}

			if !configDirChanged {
				svcStatus, svcErr := webStatusFunc()
				if svcErr != nil {
					if !errors.Is(svcErr, service.ErrUnsupportedOS) {
						return fmt.Errorf("check web service status: %w", svcErr)
					}
					fmt.Fprintln(cmd.OutOrStdout(), "○ actr web dashboard is stopped.")
				} else {
					switch svcStatus {
					case "running":
						fmt.Fprintln(cmd.OutOrStdout(), "● actr web dashboard service is running.")
					case "installed/stopped":
						fmt.Fprintln(cmd.OutOrStdout(), "○ actr web dashboard is stopped (OS service installed).")
					default:
						fmt.Fprintln(cmd.OutOrStdout(), "○ actr web dashboard is stopped.")
					}
				}
			} else {
				fmt.Fprintln(cmd.OutOrStdout(), "○ actr web dashboard is stopped.")
			}

			effectiveHost := strings.TrimSpace(hostFlag)
			if effectiveHost == "" {
				effectiveHost = strings.TrimSpace(yamlCfg.Host)
			}
			if effectiveHost == "" {
				effectiveHost = resolveDefaultHost()
			}
			maybePrintHeadlessWebTip(cmd, effectiveHost)
			return nil
		},
	}

	cmd.Flags().StringVar(&configDirFlag, "config-dir", config.DefaultConfigDir(), "path to directory containing runner configuration and daemon socket")
	cmd.Flags().StringVar(&hostFlag, "host", "", "host/interface used by the dashboard (defaults to recorded bind address or ACTR_WEB_HOST)")
	_ = cmd.MarkFlagDirname("config-dir")
	return cmd
}

func buildBackgroundWebArgs(opts webStartOptions) []string {
	args := []string{
		"web", "--foreground",
		"--port", strconv.Itoa(opts.port),
		"--host", opts.host,
		"--no-open",
		fmt.Sprintf("--secure-cookie=%t", opts.secureCookie),
	}
	if opts.devMode {
		args = append(args, "--dev")
	}
	if opts.demoMode {
		args = append(args, "--demo")
	}
	if opts.cfgDir != "" {
		args = append(args, "--config-dir", opts.cfgDir)
	}
	if opts.sockPath != "" {
		args = append(args, "--sock", opts.sockPath)
	}
	return args
}

func startWebBackground(cmd *cobra.Command, opts webStartOptions) error {
	port, host, noOpen, cfgDir := opts.port, opts.host, opts.noOpen, opts.cfgDir
	if host == "" {
		host = service.DefaultWebHost
	}
	opts.host = host
	// 1. Check if already running (before generating a new random token)
	if info, err := readWebPID(cfgDir); err == nil {
		if isProcessAlive(info.PID) {
			if checkServerHealthWithAuth(host, info.Port, opts.authToken) {
				serverURL := fmt.Sprintf("http://%s", net.JoinHostPort(webDisplayHost(host), strconv.Itoa(info.Port)))
				fmt.Fprintf(cmd.OutOrStdout(), "🚀 actr web dashboard is already running at %s (PID %d)\n", serverURL, info.PID)
				if !noOpen {
					_ = openBrowserFunc(serverURL)
				}
				return nil
			}
			return fmt.Errorf("actr web dashboard process is already running (PID %d) but unresponsive at port %d; stop it first with 'actr web stop'", info.PID, info.Port)
		}
		// Stale PID file: process is dead
		_ = removeWebPID(cfgDir)
	}

	token, generatedToken, err := resolveWebAuthToken(host, opts.authToken)
	if err != nil {
		return err
	}

	// 2. Resolve executable
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to determine executable path: %w", err)
	}

	args := buildBackgroundWebArgs(opts)

	child := platform.CommandContext(context.Background(), exe, args...)
	// Pass auth token via environment variable rather than argv so it is not exposed in process listings.
	if token != "" {
		platform.ApplyCommandEnv(child, os.Environ(), map[string]string{"ACTR_WEB_TOKEN": token})
	}
	setSysProcAttr(child)

	if err := os.MkdirAll(cfgDir, 0700); err != nil {
		return fmt.Errorf("create config dir %s: %w", cfgDir, err)
	}
	logPath := webLogPath(cfgDir)
	if fi, err := os.Stat(logPath); err == nil && fi.Size() > 5*1024*1024 {
		_ = os.Rename(logPath, logPath+".1")
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err == nil {
		child.Stdout = logFile
		child.Stderr = logFile
		defer func() { _ = logFile.Close() }()
	}

	if err := child.Start(); err != nil {
		return fmt.Errorf("failed to spawn web dashboard process: %w", err)
	}

	childErrChan := make(chan error, 1)
	go func() {
		childErrChan <- child.Wait()
	}()

	// 3. Poll checkServerHealth until server is ready (up to 4 seconds)
	serverURL := fmt.Sprintf("http://%s", net.JoinHostPort(webDisplayHost(host), strconv.Itoa(port)))
	deadline := time.Now().Add(4 * time.Second)
	ready := false

	for time.Now().Before(deadline) {
		effectivePort := port
		if effectivePort == 0 {
			if pidInfo, err := readWebPID(cfgDir); err == nil && pidInfo.Port > 0 {
				effectivePort = pidInfo.Port
			}
		}
		if effectivePort > 0 && checkServerHealthWithAuth(host, effectivePort, token) {
			ready = true
			serverURL = fmt.Sprintf("http://%s", net.JoinHostPort(webDisplayHost(host), strconv.Itoa(effectivePort)))
			break
		}
		select {
		case err := <-childErrChan:
			if err != nil {
				return fmt.Errorf("web dashboard exited unexpectedly (%w): check logs at %s", err, logPath)
			}
			return fmt.Errorf("web dashboard exited unexpectedly: check logs at %s", logPath)
		default:
		}
		time.Sleep(100 * time.Millisecond)
	}

	if !ready {
		_ = child.Process.Kill()
		return fmt.Errorf("timed out waiting for web dashboard to start on %s (check logs at %s)", serverURL, logPath)
	}

	fmt.Fprintf(cmd.OutOrStdout(), "🚀 actr web dashboard started in background at %s (PID %d)\n", serverURL, child.Process.Pid)
	if !isLoopbackHost(host) {
		fmt.Fprintln(cmd.OutOrStdout(), "⚠️  Bound to a non-loopback address over plain HTTP; use SSH tunneling, a private VPN, or a TLS reverse proxy.")
	}
	if generatedToken {
		fmt.Fprintf(cmd.OutOrStdout(), "🔑 Generated auth token: %s\n", token)
		fmt.Fprintf(cmd.OutOrStdout(), "   Open %s/?token=%s (or pass Authorization: Bearer <token>)\n", serverURL, token)
	}
	fmt.Fprintln(cmd.OutOrStdout(), "To stop: actr web stop | Status: actr web status")

	if !noOpen {
		openURL := serverURL
		if generatedToken {
			openURL = serverURL + "/?token=" + token
		}
		_ = openBrowserFunc(openURL)
	}

	return nil
}

func runWebForeground(cmd *cobra.Command, opts webStartOptions) error {
	port, host, devMode, noOpen, demoMode, cfgDir, sockPath := opts.port, opts.host, opts.devMode, opts.noOpen, opts.demoMode, opts.cfgDir, opts.sockPath
	if host == "" {
		host = service.DefaultWebHost
	}
	token, generatedToken, err := resolveWebAuthToken(host, opts.authToken)
	if err != nil {
		return err
	}

	if info, err := readWebPID(cfgDir); err == nil && isProcessAlive(info.PID) {
		displayHost := webDisplayHost(info.Host)
		return fmt.Errorf("actr web dashboard is already running at http://%s (PID %d)", net.JoinHostPort(displayHost, strconv.Itoa(info.Port)), info.PID)
	}

	if err := os.MkdirAll(cfgDir, 0700); err != nil {
		return fmt.Errorf("create config dir %s: %w", cfgDir, err)
	}

	lockPath := filepath.Join(cfgDir, "web.lock")
	wLock, err := acquireFileLock(lockPath)
	if err != nil {
		return fmt.Errorf("acquire web lock (%s): %w", lockPath, err)
	}
	defer func() { _ = wLock.Release() }()

	serverCfg := web.ServerConfig{
		Port:         port,
		Host:         host,
		AuthToken:    token,
		SecureCookie: opts.secureCookie,
		ConfigDir:    cfgDir,
		DevMode:      devMode,
		Version:      GetVersion(),
	}

	masker := engine.NewSecretMasker()

	var tmpDemoDir string
	defer func() {
		if tmpDemoDir != "" {
			_ = os.RemoveAll(tmpDemoDir)
		}
	}()

	if demoMode {
		var err error
		tmpDemoDir, err = os.MkdirTemp("", "actr-demo-web-*")
		if err != nil {
			return fmt.Errorf("create demo temp dir: %w", err)
		}
		demoStore, err := history.NewSQLiteStore(filepath.Join(tmpDemoDir, "demo_history.db"))
		if err != nil {
			return fmt.Errorf("create demo sqlite store: %w", err)
		}
		defer func() { _ = demoStore.Close() }()

		if err := demo.SeedHistoryStore(demoStore); err != nil {
			return fmt.Errorf("seed demo history store: %w", err)
		}

		tmpSock := filepath.Join(os.TempDir(), fmt.Sprintf("actr-demo-web-%d.sock", os.Getpid()))
		demoCtx, cancel := context.WithCancel(cmd.Context())
		defer cancel()

		demoServer, err := demo.StartServerWithStore(demoCtx, tmpSock, demoStore)
		if err != nil {
			return fmt.Errorf("start demo monitor server: %w", err)
		}
		defer func() {
			_ = demoServer.Stop()
			_ = os.Remove(tmpSock)
		}()

		mClient := monitor.NewClient(tmpSock)
		mAdapter := &monitorClientAdapter{client: mClient}
		serverCfg.EventSubscriber = mAdapter
		serverCfg.MetricsProvider = mAdapter
		serverCfg.UptimeProvider = mAdapter
		serverCfg.DemoMode = true
		serverCfg.MaxConcurrentJobs = demoMaxConcurrentJobs()

		hAdapter := newHistoryRunStoreAdapter(demoStore, mClient)
		hAdapter.demoMode = true
		serverCfg.RunStore = hAdapter

		serverCfg.RunnerProvider = &demoRunnerProvider{}
		demoSecMgr := newDemoSecretManager()
		serverCfg.SecretManager = demoSecMgr
		for _, sec := range demoSecMgr.listSecretsInternal() {
			masker.AddMask(sec.Value)
		}
		serverCfg.DaemonController = &demoDaemonController{status: "running"}
	} else {
		// 1. Monitor Client (EventSubscriber & MetricsProvider)
		// Always initialize when sockPath is available because monitor.Client dials lazily on HTTP request
		if sockPath == "" {
			sockPath = filepath.Join(cfgDir, "daemon.sock")
		}
		serverCfg.DaemonSocket = sockPath
		serverCfg.MaxConcurrentJobs = resolveMaxConcurrentJobsForDir(cfgDir)
		var mClient *monitor.Client
		if sockPath != "" {
			mClient = monitor.NewClient(sockPath)
			mAdapter := &monitorClientAdapter{client: mClient}
			serverCfg.EventSubscriber = mAdapter
			serverCfg.MetricsProvider = mAdapter
			serverCfg.UptimeProvider = mAdapter
		}

		// 2. History RunStore
		dbPath := filepath.Join(cfgDir, "history.db")
		if store, err := history.NewSQLiteStore(dbPath); err == nil && store != nil {
			defer func() { _ = store.Close() }()
			serverCfg.RunStore = newHistoryRunStoreAdapter(store, mClient)
		}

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
	serverCfg.Masker = masker

	srv := web.NewServer(serverCfg)

	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := srv.Start(ctx); err != nil {
		return fmt.Errorf("failed to start web dashboard on port %d: %w", port, err)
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

	if err := writeWebPIDInfo(cfgDir, webPIDInfo{
		PID:       os.Getpid(),
		Port:      actualPort,
		Host:      host,
		Managed:   opts.managed,
		StartedAt: time.Now().UTC(),
	}); err != nil {
		logger.Debug("[web] Failed to write PID file: %v", err)
	}
	defer func() { _ = removeOwnWebPID(cfgDir) }()

	serverURL := fmt.Sprintf("http://%s", net.JoinHostPort(webDisplayHost(host), strconv.Itoa(actualPort)))
	fmt.Fprintf(cmd.OutOrStdout(), "🚀 actr web dashboard running at %s (PID %d)\n", serverURL, os.Getpid())
	if !isLoopbackHost(host) {
		fmt.Fprintln(cmd.OutOrStdout(), "⚠️  Bound to a non-loopback address over plain HTTP; use SSH tunneling, a private VPN, or a TLS reverse proxy.")
	}
	if generatedToken {
		fmt.Fprintf(cmd.OutOrStdout(), "🔑 Generated auth token: %s\n", token)
		fmt.Fprintf(cmd.OutOrStdout(), "   Open %s/?token=%s (or pass Authorization: Bearer <token>)\n", serverURL, token)
	}
	if devMode {
		fmt.Fprintln(cmd.OutOrStdout(), "🛠️  Development mode enabled (proxy ready)")
	}
	fmt.Fprintln(cmd.OutOrStdout(), "Press Ctrl+C to stop")

	if !noOpen {
		openURL := serverURL
		if generatedToken {
			openURL = serverURL + "/?token=" + token
		}
		go func() {
			select {
			case <-time.After(100 * time.Millisecond):
				_ = openBrowserFunc(openURL)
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
	client   *monitor.Client
	mu       sync.Mutex
	samples  map[string][]*monitor.TelemetrySample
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

func newHistoryRunStoreAdapter(store *history.SQLiteStore, client *monitor.Client) *historyRunStoreAdapter {
	return &historyRunStoreAdapter{
		store:   store,
		client:  client,
		samples: make(map[string][]*monitor.TelemetrySample),
	}
}

func (a *historyRunStoreAdapter) GetRuns(ctx context.Context, limit, offset int, repo, status, q string) ([]*history.RunRecord, int, error) {
	slice, total, err := a.store.QueryRunsContext(ctx, limit, offset, repo, status, q)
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
	if a.demoMode {
		now := time.Now().UTC()
		var samples []*monitor.TelemetrySample
		for i := 20; i >= 0; i-- {
			t := now.Add(-time.Duration(i*10) * time.Second)
			factor := float64(20-i) / 20.0
			cpu := 25.0 + 45.0*factor + float64((i*7)%15)
			mem := uint64(180*1024*1024) + uint64(factor*float64(120*1024*1024))
			diskWrite := uint64(2*1024*1024) + uint64((i%4)*1024*1024)
			diskRead := uint64(5*1024*1024) + uint64((i%3)*2*1024*1024)
			samples = append(samples, &monitor.TelemetrySample{
				Timestamp:        t,
				StepCPU:          cpu,
				StepRSSBytes:     mem,
				HostCPU:          cpu,
				HostMemUsed:      mem,
				DiskWriteRate:    diskWrite,
				StepDiskReadRate: diskRead,
				NetRxRate:        uint64(512 * 1024),
				NetTxRate:        uint64(128 * 1024),
			})
		}
		return samples, nil
	}

	// Prefer real persisted telemetry samples from SQLite when available.
	if a.store != nil {
		if persisted, err := a.store.GetRunTelemetryContext(ctx, runID, 0); err == nil && len(persisted) > 0 {
			return persisted, nil
		}
	}

	// If live daemon client is connected, try to sample live telemetry OUTSIDE mutex lock
	var liveSample *monitor.TelemetrySample
	if a.client != nil {
		if snap, err := a.client.GetSnapshot(ctx); err == nil && snap != nil && snap.Telemetry != nil {
			isActiveForRun := false
			for _, job := range snap.ActiveJobs {
				if job != nil && job.ID == runID {
					isActiveForRun = true
					break
				}
			}
			if isActiveForRun {
				sampleCopy := *snap.Telemetry
				liveSample = &sampleCopy
			}
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	if liveSample != nil {
		existing := a.samples[runID]
		if len(existing) == 0 || !existing[len(existing)-1].Timestamp.Equal(liveSample.Timestamp) {
			existing = append(existing, liveSample)
			if len(existing) > 60 {
				existing = existing[len(existing)-60:]
			}
			// Cap total tracked runs in a.samples to prevent unbounded growth
			if len(a.samples) >= 50 && a.samples[runID] == nil {
				for k := range a.samples {
					delete(a.samples, k)
					break
				}
			}
			a.samples[runID] = existing
		}
	}

	if len(a.samples[runID]) > 0 {
		out := make([]*monitor.TelemetrySample, len(a.samples[runID]))
		for i, s := range a.samples[runID] {
			sampleCopy := *s
			out[i] = &sampleCopy
		}
		return out, nil
	}

	// For completed/historical runs, synthesize samples from RunMetricsSummary if available
	if a.store != nil {
		run, err := a.store.GetRunContext(ctx, runID)
		if err == nil && run != nil && (run.MetricsSummary.PeakCPUPercent > 0 || run.MetricsSummary.PeakRSSBytes > 0) {
			startTime := run.StartedAt
			if startTime.IsZero() {
				startTime = time.Now().Add(-time.Duration(run.DurationSec) * time.Second)
			}
			duration := time.Duration(run.DurationSec) * time.Second
			if duration <= 0 {
				duration = 30 * time.Second
			}
			points := 10
			var syn []*monitor.TelemetrySample
			for i := 0; i <= points; i++ {
				frac := float64(i) / float64(points)
				t := startTime.Add(time.Duration(float64(duration) * frac))
				cpu := run.MetricsSummary.PeakCPUPercent * (0.3 + 0.7*frac)
				mem := uint64(float64(run.MetricsSummary.PeakRSSBytes) * (0.4 + 0.6*frac))
				diskRate := uint64(0)
				if run.DurationSec > 0 {
					diskRate = run.MetricsSummary.TotalDiskWrittenBytes / uint64(run.DurationSec)
				}
				netRate := uint64(0)
				if run.DurationSec > 0 {
					netRate = (run.MetricsSummary.TotalNetRxBytes + run.MetricsSummary.TotalNetTxBytes) / uint64(run.DurationSec)
				}
				syn = append(syn, &monitor.TelemetrySample{
					Timestamp:     t,
					StepCPU:       cpu,
					StepRSSBytes:  mem,
					HostCPU:       cpu,
					HostMemUsed:   mem,
					DiskWriteRate: diskRate,
					NetRxRate:     netRate / 2,
					NetTxRate:     netRate / 2,
				})
			}
			return syn, nil
		}
	}

	return []*monitor.TelemetrySample{}, nil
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
	snap, err := a.client.GetSnapshot(ctx)
	if err != nil {
		return 0, err
	}
	if snap == nil {
		return 0, nil
	}
	return snap.UptimeSeconds, nil
}

func resolveMaxConcurrentJobsForDir(cfgDir string) int {
	if cfgDir == "" {
		return 0
	}
	for _, name := range []string{"config.yaml", "config.yml", "supervisor.yaml", "supervisor.yml"} {
		p := filepath.Join(cfgDir, name)
		if config.IsMultiRepoConfig(p) {
			if supCfg, err := config.LoadSupervisorConfig(p); err == nil && supCfg != nil {
				return supCfg.Global.MaxConcurrentJobs
			}
		}
	}
	if rCfg, err := config.LoadRunnerConfig(cfgDir); err == nil && rCfg != nil {
		return 1
	}
	return 0
}

func demoMaxConcurrentJobs() int {
	runners, err := (&demoRunnerProvider{}).GetRunners(context.Background())
	if err != nil {
		return 0
	}
	total := 0
	for _, r := range runners {
		if r.MaxConcurrency > 0 {
			total += r.MaxConcurrency
		}
	}
	return total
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

// demoRunnerProvider satisfies web.RunnerProvider with representative runner topology.
type demoRunnerProvider struct{}

var _ web.RunnerProvider = (*demoRunnerProvider)(nil)

func (d *demoRunnerProvider) GetRunners(ctx context.Context) ([]web.RunnerInfo, error) {
	return []web.RunnerInfo{
		{
			Repo:           "adrijshikhar/actr",
			Name:           "actr-runner-darwin-01",
			Labels:         []string{"self-hosted", "macOS", "ARM64", "actr"},
			MaxConcurrency: 4,
			ActiveSlots:    2,
			QueuedJobs:     1,
			Status:         "online",
		},
		{
			Repo:           "adrijshikhar/aim",
			Name:           "aim-runner-linux-02",
			Labels:         []string{"self-hosted", "Linux", "X64", "docker"},
			MaxConcurrency: 4,
			ActiveSlots:    1,
			QueuedJobs:     0,
			Status:         "online",
		},
	}, nil
}

// demoDaemonController satisfies web.DaemonController with interactive state toggle.
type demoDaemonController struct {
	mu     sync.Mutex
	status string
}

var _ web.DaemonController = (*demoDaemonController)(nil)

func (d *demoDaemonController) Status() (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.status == "" {
		d.status = "running"
	}
	return d.status, nil
}

func (d *demoDaemonController) Start() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.status = "running"
	return nil
}

func (d *demoDaemonController) Stop() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.status = "stopped"
	return nil
}
