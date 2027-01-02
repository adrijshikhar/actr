package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/spf13/cobra"
)

var (
	lingerFunc     = service.Linger
	addressesFunc  = localAddresses
	healthWaitFunc = waitForHealth

	serviceConfigDirFunc = service.RunnerConfigDir
	headlessOS           = runtime.GOOS
)

type headlessOptions struct {
	headless  bool
	name      string
	host      string
	port      int
	publicURL string
	allowHTTP bool
}

func addHeadlessFlags(cmd *cobra.Command) *headlessOptions {
	o := &headlessOptions{}
	f := cmd.Flags()
	f.BoolVar(&o.headless, "headless", false, "set up the runner and a web server that asks for an access key")
	f.StringVar(&o.name, "name", "", "name of this server (with --headless)")
	f.StringVar(&o.host, "host", "", "host/interface of the web server (with --headless)")
	f.IntVar(&o.port, "port", 0, "port of the web server (with --headless)")
	f.StringVar(&o.publicURL, "public-url", "", "HTTPS address that people use (with --headless)")
	f.BoolVar(&o.allowHTTP, "allow-http", false, "serve plain HTTP on the network (with --headless)")
	return o
}

func checkHeadlessFlags(cmd *cobra.Command) error {
	for _, name := range []string{"name", "host", "port", "public-url", "allow-http"} {
		if cmd.Flags().Changed(name) {
			return errors.New("--name, --host, --port, --public-url and --allow-http need --headless")
		}
	}
	return nil
}

// headlessWebConfig is the saved web config with the changed flags on top.
func headlessWebConfig(cmd *cobra.Command, cfgDir string, o *headlessOptions) (config.WebYAMLConfig, error) {
	cfg, err := config.LoadWebYAMLConfig(cfgDir)
	if err != nil {
		return cfg, err
	}
	changed := cmd.Flags().Changed
	if changed("name") {
		cfg.Name = o.name
	}
	if changed("host") {
		cfg.Host = o.host
	}
	if changed("allow-http") {
		cfg.AllowHTTP = o.allowHTTP
	}
	if changed("public-url") {
		cfg.PublicURL = o.publicURL
		if o.publicURL != "" && !changed("host") {
			cfg.Host = service.DefaultWebHost
		}
	} else if changed("host") && changed("allow-http") && o.allowHTTP {
		// A kept public_url would leave the cookie HTTPS only, so nobody could log in.
		cfg.PublicURL = ""
	}
	if cfg.PublicURL == "" && changed("host") && changed("allow-http") && o.allowHTTP {
		cfg.SecureCookie = new(bool)
	}

	port := 0
	if cfg.Port != nil {
		port = *cfg.Port
	}
	if changed("port") {
		port = o.port
	} else if cfg.Port == nil {
		// Older versions kept the port only in the service file.
		if info, err := readWebPID(cfgDir); err == nil && info.Managed && isProcessAlive(info.PID) {
			port = info.Port
		}
	}
	port = effectivePort(port, true)
	cfg.Port = &port
	return cfg, cfg.Validate()
}

func printSafeWays(w io.Writer, name, dirFlag string) {
	suffix := dirFlag
	if name != "" {
		suffix = " --name " + name + dirFlag
	}
	addresses := addressesFunc()
	if len(addresses) == 0 {
		addresses = []string{"<address of this computer>"}
	}
	fmt.Fprintln(w, "Other machines need a safe way to reach this server. Use one of these:")
	fmt.Fprintf(w, "  actr service install --headless --public-url https://<your-domain>%s\n", suffix)
	for _, a := range addresses {
		fmt.Fprintf(w, "  actr service install --headless --host %s --allow-http%s\n", a, suffix)
	}
}

// checkRunnerFolder refuses a dashboard that could not see the runner which is running.
func checkRunnerFolder(cfgDir string) error {
	status, err := serviceStatusFunc()
	if err != nil || (status != "running" && status != "starting" && status != "stopping") {
		return nil //nolint:nilerr // installHeadlessRunner reports a status error
	}
	other := serviceConfigDirFunc()
	if other == "" || sameFolder(other, cfgDir) {
		return nil
	}
	wanted, err := filepath.Abs(cfgDir)
	if err != nil {
		return err
	}
	return fmt.Errorf("The runner service runs with the config folder %s, not %s. Run this command again with --config-dir %s, or stop the runner with \"actr service stop\" when it has no jobs and then run it again.", //nolint:staticcheck // shown to the user as it is
		other, wanted, service.ShellQuote(other))
}

func sameFolder(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA == nil && errB == nil && absA == absB {
		return true
	}
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}

// installHeadlessRunner never stops or restarts a runner, which may have jobs.
func installHeadlessRunner(w io.Writer, cfgDir, binPath, dirFlag string) error {
	status, err := serviceStatusFunc()
	if err != nil {
		return fmt.Errorf("get service status: %w", err)
	}
	switch status {
	case "stopping":
		return errors.New("runner service is stopping, retry installation after it stops")
	case "running", "starting":
		fmt.Fprintln(w, "Runner service was running already and was left as it is.")
		return nil
	}
	registered := runnerConfigured(cfgDir)
	// runit starts a new service folder at once, and an unregistered runner only fails.
	if !registered && headlessOS == "android" {
		fmt.Fprintf(w, "Register the runner: actr register%s\nThen run: actr service install --headless%s\n", dirFlag, dirFlag)
		return nil
	}
	if err := serviceInstallFunc(binPath, cfgDir); err != nil {
		return fmt.Errorf("install service: %w", err)
	}
	if !registered {
		fmt.Fprintf(w, "Register the runner: actr register%s\n", dirFlag)
		return nil
	}
	if err := serviceStartFunc(); err != nil {
		return fmt.Errorf("start service: %w", err)
	}
	fmt.Fprintln(w, "Runner service installed and started.")
	return nil
}

func startHeadlessWeb(ctx context.Context, cfgDir, host string, port int) error {
	running, err := isManagedWebServiceRunning()
	if err != nil {
		return err
	}
	if running {
		if err := webStopFunc(); err != nil {
			return fmt.Errorf("stop web service: %w", err)
		}
	}
	if err := webStartFunc(); err != nil {
		return fmt.Errorf("start web service: %w", err)
	}
	return healthWaitFunc(ctx, cfgDir, host, port)
}

func headlessURL(cfg config.WebYAMLConfig) string {
	if cfg.PublicURL != "" {
		return cfg.PublicURL
	}
	host := strings.Trim(cfg.Host, "[]")
	if host == "0.0.0.0" || host == "::" {
		host = "<address of this computer>"
		if addresses := addressesFunc(); len(addresses) > 0 {
			host = addresses[0]
		}
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(*cfg.Port))
}

func runHeadlessInstall(cmd *cobra.Command, cfgDir, binPath string, o *headlessOptions) (retErr error) {
	// The flag list would push the key and the reason off the screen.
	cmd.SilenceUsage = true
	out := cmd.OutOrStdout()
	cfg, err := headlessWebConfig(cmd, cfgDir, o)
	if err != nil {
		return err
	}
	// Printed commands must reach the same config folder as this one.
	dirFlag := ""
	if cmd.Flags().Changed("config-dir") {
		abs, err := filepath.Abs(cfgDir)
		if err != nil {
			return err
		}
		dirFlag = " --config-dir " + service.ShellQuote(abs)
	}
	if cfg.PublicURL == "" && (isLoopbackHost(cfg.Host) || !cfg.AllowHTTP) {
		printSafeWays(out, o.name, dirFlag)
		return errors.New("no safe way for other machines to reach this server")
	}

	username, lingering, err := lingerFunc(cmd.Context())
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: could not check linger: %v\n", err)
	} else if !lingering {
		return fmt.Errorf("Services of %s stop when you log out. Run \"sudo loginctl enable-linger %s\", then run this command again.", username, username) //nolint:staticcheck // shown to the user as it is
	}
	if info, err := readWebPID(cfgDir); err == nil && !info.Managed && isProcessAlive(info.PID) {
		return fmt.Errorf("A dashboard is already running (PID %d). Run \"actr web stop%s\" first.", info.PID, dirFlag) //nolint:staticcheck // shown to the user as it is
	}

	if err := checkRunnerFolder(cfgDir); err != nil {
		return err
	}

	restore, err := keepWebConfig(cfgDir)
	if err != nil {
		return fmt.Errorf("read web config: %w", err)
	}
	// A failed install must not change what the next start of a dashboard reads.
	webInstalled := false
	defer func() {
		if retErr != nil && !webInstalled {
			retErr = errors.Join(retErr, restore())
		}
	}()
	if err := config.SaveWebConfig(cfgDir, cfg); err != nil {
		return fmt.Errorf("save web config: %w", err)
	}
	if err := installHeadlessRunner(out, cfgDir, binPath, dirFlag); err != nil {
		return err
	}

	// Only the token from the config: the service does not get the environment of this shell.
	var key bytes.Buffer
	created, err := printFirstKey(&key, webauth.Open(cfgDir, strings.TrimSpace(cfg.AuthToken)))
	if err != nil {
		return err
	}
	if !created {
		fmt.Fprintf(&key, "Access keys stay as they are. Lost one? Run \"actr keys list%s\", then \"actr keys rotate <name>%s\".\n", dirFlag, dirFlag)
	}

	if err = webInstallFunc(binPath, cfgDir, true); err != nil {
		err = fmt.Errorf("install web service: %w", err)
	} else {
		webInstalled = true
		err = startHeadlessWeb(cmd.Context(), cfgDir, cfg.Host, *cfg.Port)
	}
	if err != nil {
		// The key is shown one time, so it must not get lost here.
		_, _ = out.Write(key.Bytes())
		return err
	}
	if _, err := fmt.Fprintf(out, "Server running at %s\n%s", headlessURL(cfg), key.String()); err != nil && created {
		return fmt.Errorf("show the access key, run \"actr keys rotate main%s\" to get another one: %w", dirFlag, err)
	}
	fmt.Fprintln(out, "Browser:    open the address and enter the access key")
	fmt.Fprintf(out, "More keys:  actr keys create <name>%s\n", dirFlag)
	switch headlessOS {
	case "android":
		fmt.Fprintln(out, "A start after a reboot needs the Termux:Boot app.")
	case "darwin":
		fmt.Fprintln(out, "The runner and the web server run only while you are logged in.")
	}
	return nil
}

// localAddresses lists the IPv4 addresses that other machines can use.
func localAddresses() []string {
	var out []string
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsGlobalUnicast() {
				out = append(out, n.IP.String())
			}
		}
	}
	if len(out) > 0 {
		return out
	}
	// Android does not let an app list interfaces. A UDP dial sends nothing.
	conn, err := (&net.Dialer{}).DialContext(context.Background(), "udp4", "192.0.2.1:9")
	if err != nil {
		return nil
	}
	defer func() { _ = conn.Close() }()
	if a, ok := conn.LocalAddr().(*net.UDPAddr); ok && !a.IP.IsLoopback() {
		out = append(out, a.IP.String())
	}
	return out
}

// waitForHealth waits for the dashboard of this config folder, not for any server on the port.
func waitForHealth(ctx context.Context, cfgDir, host string, port int) error {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	answered := false
	for {
		if checkServerHealthWithAuth(host, port, "") {
			answered = true
			if isManagedDashboard(cfgDir, host, port) {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			if answered {
				return fmt.Errorf("port %d answers, but it is not the dashboard of this config folder; another program may use the port; check %s", port, service.WebLogPath(cfgDir))
			}
			return fmt.Errorf("the server did not answer within 4 seconds; check %s", service.WebLogPath(cfgDir))
		case <-ticker.C:
		}
	}
}

// isManagedDashboard reports whether the PID record names a living service process on this address.
func isManagedDashboard(cfgDir, host string, port int) bool {
	address := func(h string) string { return cmp.Or(strings.Trim(strings.TrimSpace(h), "[]"), service.DefaultWebHost) }
	info, err := readWebPID(cfgDir)
	return err == nil && info.Managed && info.Port == port && address(info.Host) == address(host) && isProcessAlive(info.PID)
}
