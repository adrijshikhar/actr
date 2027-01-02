package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/spf13/cobra"
)

var (
	lingerFunc    = service.Linger
	addressesFunc = localAddresses
	hostOS        = runtime.GOOS
)

type webInstallOptions struct {
	binPath      string
	configDir    string
	name         string
	host         string
	port         int
	publicURL    string
	secureCookie bool
	noOpen       bool
}

func newWebInstallCmd() *cobra.Command {
	o := &webInstallOptions{}
	cmd := &cobra.Command{
		Use:   "install [flags]",
		Short: "Install the actr web dashboard as a native OS service",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runWebInstall(cmd, o)
		},
	}

	f := cmd.Flags()
	f.StringVar(&o.binPath, "bin", "", "Path to actr binary (defaults to current executable)")
	f.StringVar(&o.configDir, "config-dir", config.DefaultConfigDir(), "path to directory containing runner configuration and daemon socket")
	f.StringVar(&o.name, "name", "", "name of this server")
	f.StringVar(&o.host, "host", resolveDefaultHost(), fmt.Sprintf("host/interface to bind on (default %s or ACTR_WEB_HOST)", service.DefaultWebHost))
	f.IntVarP(&o.port, "port", "p", resolveDefaultPort(), fmt.Sprintf("port to listen on (default %d or ACTR_WEB_PORT)", service.DefaultWebPort))
	f.StringVar(&o.publicURL, "public-url", "", "HTTPS address that people use")
	f.BoolVar(&o.secureCookie, "secure-cookie", resolveDefaultSecureCookie(), "set Secure flag on auth cookie (env ACTR_WEB_SECURE_COOKIE)")
	f.BoolVar(&o.noOpen, "no-open", resolveDefaultNoOpen(), "no effect: the service never opens a browser")
	_ = cmd.MarkFlagFilename("bin")
	_ = cmd.MarkFlagDirname("config-dir")
	return cmd
}

// webInstallConfig is the saved web config with the changed flags on top.
func webInstallConfig(cmd *cobra.Command, cfgDir string, o *webInstallOptions) (config.WebYAMLConfig, error) {
	cfg, err := config.LoadWebYAMLConfig(cfgDir)
	if err != nil {
		return cfg, err
	}
	if err := applyWebYAMLDefaults(cmd, cfgDir, &o.port, &o.host, nil, &o.secureCookie, nil); err != nil {
		return cfg, err
	}
	changed := cmd.Flags().Changed
	if changed("name") {
		cfg.Name = o.name
	}
	// --host and --public-url together say how the dashboard is reached: one alone resets the other.
	savedURL := cfg.PublicURL
	if changed("public-url") {
		cfg.PublicURL = o.publicURL
		if !changed("host") {
			o.host = service.DefaultWebHost
		}
	} else if changed("host") {
		cfg.PublicURL = ""
	}
	// A cookie that stays HTTPS only would let nobody log in over plain HTTP.
	if savedURL != "" && cfg.PublicURL == "" && !changed("secure-cookie") {
		o.secureCookie = false
	}
	// Older versions kept the port only in the service file.
	if !changed("port") && cfg.Port == nil && o.port == service.DefaultWebPort {
		if info, err := readWebPID(cfgDir); err == nil && info.Managed && isProcessAlive(info.PID) {
			o.port = info.Port
		}
	}
	port, secure := effectivePort(o.port, true), o.secureCookie
	cfg.Host, cfg.Port, cfg.SecureCookie = o.host, &port, &secure
	return cfg, cfg.Validate()
}

func runWebInstall(cmd *cobra.Command, o *webInstallOptions) (retErr error) {
	// The flag list would push the key and the reason off the screen.
	cmd.SilenceUsage = true
	out := cmd.OutOrStdout()
	cfgDir := resolveConfigDir(o.configDir, cmd.Flags().Changed("config-dir"))
	cfg, err := webInstallConfig(cmd, cfgDir, o)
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
	restore, err := keepWebConfig(cfgDir)
	if err != nil {
		return fmt.Errorf("read web config: %w", err)
	}
	// A failed install must not change what the next start of a dashboard reads.
	installed := false
	defer func() {
		if retErr != nil && !installed {
			retErr = errors.Join(retErr, restore())
		}
	}()
	if err := config.SaveWebConfig(cfgDir, cfg); err != nil {
		return fmt.Errorf("save web config: %w", err)
	}

	remote := isRemoteWeb(cfg.Host, cfg.PublicURL)
	var key bytes.Buffer
	created := false
	if remote {
		// Only the token from the config: the service does not get the environment of this shell.
		created, err = printFirstKey(&key, webauth.Open(cfgDir, strings.TrimSpace(cfg.AuthToken)))
		if err != nil {
			return err
		}
		if !created {
			fmt.Fprintf(&key, "Access keys stay as they are. Lost one? Run \"actr keys list%s\", then \"actr keys rotate <name>%s\".\n", dirFlag, dirFlag)
		}
	}

	if err := webInstallFunc(o.binPath, cfgDir, true); err != nil {
		// The key is shown one time, so it must not get lost here.
		_, _ = out.Write(key.Bytes())
		return fmt.Errorf("install web service: %w", err)
	}
	installed = true
	if _, err := fmt.Fprintf(out, "Web service installed successfully\n%s", key.String()); err != nil && created {
		return fmt.Errorf("show the access key, run \"actr keys rotate main%s\" to get another one: %w", dirFlag, err)
	}
	// Only the commands without --config-dir reach the OS service.
	running, err := isManagedWebServiceRunning()
	if err != nil {
		logger.Debug("could not check the web service", "error", err)
	}
	if running {
		fmt.Fprintln(out, "Restart it to use the new settings: actr web stop && actr web start")
	} else {
		fmt.Fprintln(out, "Start it:   actr web start")
	}
	if remote {
		fmt.Fprintf(out, "Browser:    open %s and enter the access key\n", serverAddress(cfg))
		fmt.Fprintf(out, "More keys:  actr keys create <name>%s\n", dirFlag)
	} else {
		fmt.Fprintf(out, "Browser:    open %s\n", serverAddress(cfg))
	}
	printWebHints(cmd, cfg, remote)
	return nil
}

func printWebHints(cmd *cobra.Command, cfg config.WebYAMLConfig, remote bool) {
	out := cmd.OutOrStdout()
	if remote {
		if cfg.PublicURL == "" && !cfg.AllowHTTP {
			fmt.Fprintln(out, "Not encrypted: others in this network can read the access key. Use --public-url with an HTTPS address if you do not trust the network.")
		}
		username, lingering, err := lingerFunc(cmd.Context())
		if err != nil {
			logger.Debug("could not check linger", "error", err)
		} else if !lingering {
			fmt.Fprintf(out, "It stops when you log out. To keep it running: sudo loginctl enable-linger %s\n", username)
		}
		if hostOS == "darwin" {
			fmt.Fprintln(out, "It runs only while you are logged in.")
		}
	}
	if hostOS == "android" {
		fmt.Fprintln(out, "A start after a reboot needs the Termux:Boot app.")
	}
}

func serverAddress(cfg config.WebYAMLConfig) string {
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
