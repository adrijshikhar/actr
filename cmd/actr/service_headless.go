package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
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

func printSafeWays(w io.Writer, name string) {
	suffix := ""
	if name != "" {
		suffix = " --name " + name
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

// installHeadlessRunner never stops or restarts a runner, which may have jobs.
func installHeadlessRunner(w io.Writer, cfgDir, binPath string) error {
	status, err := serviceStatusFunc()
	if err != nil {
		return fmt.Errorf("get service status: %w", err)
	}
	switch status {
	case "running", "starting", "stopping":
		fmt.Fprintln(w, "Runner service was running already and was left as it is.")
		return nil
	}
	if err := serviceInstallFunc(binPath, cfgDir); err != nil {
		return fmt.Errorf("install service: %w", err)
	}
	if !runnerConfigured(cfgDir) {
		fmt.Fprintln(w, "Register the runner: actr register")
		return nil
	}
	if err := serviceStartFunc(); err != nil {
		return fmt.Errorf("start service: %w", err)
	}
	fmt.Fprintln(w, "Runner service installed and started.")
	return nil
}

func startHeadlessWeb(ctx context.Context, cfgDir, binPath, host string, port int) error {
	if err := webInstallFunc(binPath, cfgDir, true); err != nil {
		return fmt.Errorf("install web service: %w", err)
	}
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
	if !healthWaitFunc(ctx, host, port) {
		return fmt.Errorf("the server did not answer within 4 seconds; check %s", webLogPath(cfgDir))
	}
	return nil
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

func runHeadlessInstall(cmd *cobra.Command, cfgDir, binPath string, o *headlessOptions) error {
	// The flag list would push the key and the reason off the screen.
	cmd.SilenceUsage = true
	out := cmd.OutOrStdout()
	cfg, err := headlessWebConfig(cmd, cfgDir, o)
	if err != nil {
		return err
	}
	if cfg.PublicURL == "" && (isLoopbackHost(cfg.Host) || !cfg.AllowHTTP) {
		printSafeWays(out, o.name)
		return errors.New("no safe way for other machines to reach this server")
	}

	username, lingering, err := lingerFunc(cmd.Context())
	if err != nil {
		fmt.Fprintf(cmd.ErrOrStderr(), "Warning: could not check linger: %v\n", err)
	} else if !lingering {
		return fmt.Errorf("Services of %s stop when you log out. Run \"sudo loginctl enable-linger %s\", then run this command again.", username, username) //nolint:staticcheck // shown to the user as it is
	}
	if info, err := readWebPID(cfgDir); err == nil && !info.Managed && isProcessAlive(info.PID) {
		return fmt.Errorf("A dashboard is already running (PID %d). Run \"actr web stop\" first.", info.PID) //nolint:staticcheck // shown to the user as it is
	}

	if err := config.SaveWebConfig(cfgDir, cfg); err != nil {
		return fmt.Errorf("save web config: %w", err)
	}
	if err := installHeadlessRunner(out, cfgDir, binPath); err != nil {
		return err
	}

	// Only the token from the config: the service does not get the environment of this shell.
	var key bytes.Buffer
	created, err := printFirstKey(&key, webauth.Open(cfgDir, cfg.AuthToken))
	if err != nil {
		return err
	}
	if !created {
		fmt.Fprintln(&key, `Access keys stay as they are. Lost one? Run "actr keys list", then "actr keys rotate <name>".`)
	}

	if err := startHeadlessWeb(cmd.Context(), cfgDir, binPath, cfg.Host, *cfg.Port); err != nil {
		// The key is shown one time, so it must not get lost here.
		_, _ = out.Write(key.Bytes())
		return err
	}
	fmt.Fprintf(out, "Server running at %s\n%s", headlessURL(cfg), key.String())
	fmt.Fprintln(out, "Browser:    open the address and enter the access key")
	fmt.Fprintln(out, "More keys:  actr keys create <name>")
	if runtime.GOOS == "android" {
		fmt.Fprintln(out, "A start after a reboot needs the Termux:Boot app.")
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

func waitForHealth(ctx context.Context, host string, port int) bool {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		if checkServerHealthWithAuth(host, port, "") {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}
