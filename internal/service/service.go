package service

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
)

// ErrUnsupportedOS is returned when native OS service management is not supported on the current platform.
var ErrUnsupportedOS = errors.New("unsupported operating system for service management")

// ErrStopPending indicates a stop request whose terminal state has not been confirmed.
var ErrStopPending = errors.New("service stop is pending")

const (
	// DefaultWebHost is the default loopback interface for the managed web service.
	DefaultWebHost = "127.0.0.1"
	// DefaultWebPort is the default TCP port for the managed web service.
	DefaultWebPort = 18490
	// daemonLogFile receives the daemon's output in the config directory (launchd and systemd).
	daemonLogFile = "daemon.log"
)

var (
	// defaultStopTimeout allows up to 30s for supervisor/daemon graceful drain on Stop().
	defaultStopTimeout = 30 * time.Second
	stopPollInterval   = 250 * time.Millisecond
)

func isServiceStoppedState(state string) bool {
	switch state {
	case "installed/stopped", "not installed", "inactive", "failed", "unknown":
		return true
	default:
		return false
	}
}

func waitForServiceStop(ctx context.Context, statusFn func(context.Context) (string, error)) error {
	ticker := time.NewTicker(stopPollInterval)
	defer ticker.Stop()

	for {
		status, err := statusFn(ctx)
		if err == nil && isServiceStoppedState(status) {
			return nil
		}
		select {
		case <-ctx.Done():
			if err != nil {
				return fmt.Errorf("%w: %w (last status error: %w)", ErrStopPending, ctx.Err(), err)
			}
			return fmt.Errorf("%w: service still %q: %w", ErrStopPending, status, ctx.Err())
		case <-ticker.C:
		}
	}
}

// WebOptions configures the managed actr web dashboard service.
// Authentication tokens are intentionally excluded from service manifests so
// secrets never appear in process arguments; configure them in config.yaml
// (global.web.auth_token, mode 0600) or via ACTR_WEB_TOKEN.
type WebOptions struct {
	Host         string
	Port         int
	SecureCookie bool
	NoOpen       bool
}

// Normalize fills defaults for unset fields and validates bounds.
func (o WebOptions) Normalize() (WebOptions, error) {
	o.Host = strings.TrimSpace(o.Host)
	if o.Host == "" {
		o.Host = DefaultWebHost
	}
	if strings.ContainsAny(o.Host, "\r\n\x00 \t") {
		return WebOptions{}, fmt.Errorf("invalid web host %q", o.Host)
	}
	if o.Port == 0 {
		o.Port = DefaultWebPort
	}
	if o.Port < 1 || o.Port > 65535 {
		return WebOptions{}, fmt.Errorf("invalid web port %d; must be between 1 and 65535", o.Port)
	}
	return o, nil
}

func resolveWorkDir(configDirs ...string) string {
	workDir := config.DefaultConfigDir()
	if len(configDirs) > 0 && configDirs[0] != "" {
		if abs, err := filepath.Abs(configDirs[0]); err == nil {
			workDir = abs
		} else {
			workDir = configDirs[0]
		}
	}
	return workDir
}

// WebCLIArgs returns the normalized CLI arguments used when launching the web
// dashboard as a managed OS service.
func WebCLIArgs(workDir string, opts WebOptions) ([]string, error) {
	norm, err := opts.Normalize()
	if err != nil {
		return nil, err
	}
	return webCLIArgs(workDir, norm), nil
}

func webCLIArgs(workDir string, opts WebOptions) []string {
	return []string{
		"web",
		"--foreground",
		"--managed",
		"--host", opts.Host,
		"--port", strconv.Itoa(opts.Port),
		fmt.Sprintf("--no-open=%t", opts.NoOpen),
		fmt.Sprintf("--secure-cookie=%t", opts.SecureCookie),
		"--config-dir", workDir,
	}
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func sanitizeSystemd(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", "")
	s = strings.ReplaceAll(s, "\x00", "")
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, `$`, `$$`)
	return strings.ReplaceAll(s, "%", "%%")
}

func escapeSystemdPath(p string) string {
	p = sanitizeSystemd(p)
	return strings.ReplaceAll(p, " ", `\x20`)
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func darwinPathEnv() string {
	home, _ := os.UserHomeDir()
	pathEnv := os.Getenv("PATH")
	if pathEnv == "" {
		pathEnv = "/usr/bin:/bin:/usr/sbin:/sbin"
	}
	standardPaths := []string{
		"/opt/homebrew/bin",
		"/opt/homebrew/sbin",
		"/usr/local/bin",
	}
	if home != "" {
		standardPaths = append(standardPaths,
			filepath.Join(home, ".cargo", "bin"),
			filepath.Join(home, ".bun", "bin"),
			filepath.Join(home, ".local", "bin"),
		)
	}
	for _, p := range standardPaths {
		if !strings.Contains(":"+pathEnv+":", ":"+p+":") {
			pathEnv = p + ":" + pathEnv
		}
	}
	return pathEnv
}

func generateDarwinPlist(label, binPath, workDir, logFile string, args []string) string {
	home, _ := os.UserHomeDir()
	pathEsc := xmlEscape(darwinPathEnv())
	homeEsc := xmlEscape(home)
	workEsc := xmlEscape(workDir)
	logEsc := xmlEscape(filepath.Join(workDir, logFile))

	var argXML strings.Builder
	argXML.WriteString("        <string>")
	argXML.WriteString(xmlEscape(binPath))
	argXML.WriteString("</string>\n")
	for _, arg := range args {
		argXML.WriteString("        <string>")
		argXML.WriteString(xmlEscape(arg))
		argXML.WriteString("</string>\n")
	}

	exitTimeoutXML := ""
	if label == "com.github.actr" {
		exitTimeoutXML = "    <key>ExitTimeOut</key>\n    <integer>35</integer>\n"
	}

	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>%s</string>
    <key>ProgramArguments</key>
    <array>
%s    </array>
    <key>WorkingDirectory</key>
    <string>%s</string>
    <key>EnvironmentVariables</key>
    <dict>
        <key>PATH</key>
        <string>%s</string>
        <key>HOME</key>
        <string>%s</string>
    </dict>
    <key>StandardOutPath</key>
    <string>%s</string>
    <key>StandardErrorPath</key>
    <string>%s</string>
    <key>ProcessType</key>
    <string>Standard</string>
    <key>Nice</key>
    <integer>0</integer>
%s    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
</dict>
</plist>`, xmlEscape(label), argXML.String(), workEsc, pathEsc, homeEsc, logEsc, logEsc, exitTimeoutXML)
}

// GenerateDarwinPlist generates a launchd property list XML string for the macOS runner service.
// Note: launchd owns the StandardOutPath/StandardErrorPath file descriptors directly and has no
// native log-size cap directive; rotating daemon.log without breaking launchd FD ownership is
// intentionally left to external log management (unlike Termux runit, which uses svlogd).
func GenerateDarwinPlist(binPath, workDir string) string {
	return generateDarwinPlist(
		"com.github.actr",
		binPath,
		workDir,
		daemonLogFile,
		[]string{"run", "--config-dir", workDir},
	)
}

// GenerateDarwinWebPlist generates a launchd property list XML string for the macOS web service.
func GenerateDarwinWebPlist(binPath, workDir string, opts WebOptions) (string, error) {
	norm, err := opts.Normalize()
	if err != nil {
		return "", err
	}
	return generateDarwinPlist(
		"com.github.actr.web",
		binPath,
		workDir,
		"web.log",
		webCLIArgs(workDir, norm),
	), nil
}

func generateLinuxUnit(description, binPath, workDir, logFile string, args []string) string {
	home, _ := os.UserHomeDir()
	pathEnv := os.Getenv("PATH")
	if pathEnv == "" {
		pathEnv = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
	}
	workPath := escapeSystemdPath(workDir)
	pathClean := sanitizeSystemd(pathEnv)
	homeClean := sanitizeSystemd(home)
	logPath := sanitizeSystemd(filepath.Join(workDir, logFile))

	quotedArgs := make([]string, 0, len(args)+1)
	quotedArgs = append(quotedArgs, `"`+sanitizeSystemd(binPath)+`"`)
	for _, arg := range args {
		quotedArgs = append(quotedArgs, `"`+sanitizeSystemd(arg)+`"`)
	}

	return fmt.Sprintf(`[Unit]
Description=%s
After=network.target

[Service]
ExecStart=%s
WorkingDirectory=%s
Environment="PATH=%s"
Environment="HOME=%s"
StandardOutput=append:%s
StandardError=append:%s
Restart=always
RestartSec=5

[Install]
WantedBy=default.target`, sanitizeSystemd(description), strings.Join(quotedArgs, " "), workPath, pathClean, homeClean, logPath, logPath)
}

// GenerateLinuxUnit generates a systemd service unit string for the Linux runner service.
func GenerateLinuxUnit(binPath, workDir string) string {
	return generateLinuxUnit(
		"actr GitHub Actions Runner",
		binPath,
		workDir,
		daemonLogFile,
		[]string{"run", "--config-dir", workDir},
	)
}

// GenerateLinuxWebUnit generates a systemd service unit string for the Linux web dashboard service.
func GenerateLinuxWebUnit(binPath, workDir string, opts WebOptions) (string, error) {
	norm, err := opts.Normalize()
	if err != nil {
		return "", err
	}
	return generateLinuxUnit(
		"actr Web Dashboard",
		binPath,
		workDir,
		"web.log",
		webCLIArgs(workDir, norm),
	), nil
}

func resolveBinPath(binPath string) (string, error) {
	if binPath != "" {
		return filepath.Abs(binPath)
	}
	execPath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("resolve executable path: %w", err)
	}
	return filepath.Abs(execPath)
}
