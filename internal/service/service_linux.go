//go:build linux && !android

package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/platform"
)

const (
	ServiceUnitName       = "actr.service"
	WebServiceUnitName    = "actr-web.service"
	defaultCommandTimeout = 10 * time.Second
)

var (
	unitPathFunc    = defaultUnitPath
	webUnitPathFunc = defaultWebUnitPath
	execCommand     = platform.CommandContext
)

func unitPathFor(unitName string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get user home directory: %w", err)
	}
	return filepath.Join(home, ".config", "systemd", "user", unitName), nil
}

func defaultUnitPath() (string, error) {
	return unitPathFor(ServiceUnitName)
}

func defaultWebUnitPath() (string, error) {
	return unitPathFor(WebServiceUnitName)
}

func installLinux(unitName string, pathFn func() (string, error), content string) error {
	unitPath, err := pathFn()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(unitPath), 0o700); err != nil {
		return fmt.Errorf("create systemd directory: %w", err)
	}
	if err := os.WriteFile(unitPath, []byte(content), 0o600); err != nil {
		return fmt.Errorf("write systemd unit: %w", err)
	}

	ctxReload, cancelReload := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancelReload()
	if out, err := execCommand(ctxReload, "systemctl", "--user", "daemon-reload").CombinedOutput(); err != nil {
		_ = os.Remove(unitPath)
		return fmt.Errorf("systemctl daemon-reload failed: %s: %w", strings.TrimSpace(string(out)), err)
	}

	ctxEnable, cancelEnable := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancelEnable()
	if out, err := execCommand(ctxEnable, "systemctl", "--user", "enable", unitName).CombinedOutput(); err != nil {
		_ = os.Remove(unitPath)
		return fmt.Errorf("systemctl enable failed: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func statusLinux(unitName string, pathFn func() (string, error)) (string, error) {
	unitPath, err := pathFn()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(unitPath); errors.Is(err, os.ErrNotExist) {
		return "not installed", nil
	} else if err != nil {
		return "", fmt.Errorf("stat unit %s: %w", unitPath, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancel()
	out, err := execCommand(ctx, "systemctl", "--user", "is-active", unitName).CombinedOutput()
	state := strings.TrimSpace(string(out))
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", fmt.Errorf("systemctl is-active %s failed: %w", unitName, ctxErr)
	}
	if err == nil && state == "active" {
		return "running", nil
	}
	switch state {
	case "inactive", "failed", "deactivating", "unknown":
		var exitErr *exec.ExitError
		if err == nil || errors.As(err, &exitErr) {
			return "installed/stopped", nil
		}
	}
	if err == nil {
		return "", fmt.Errorf("unexpected systemctl is-active output for %s: %q", unitName, state)
	}
	if state != "" {
		return "", fmt.Errorf("systemctl is-active %s failed: %s: %w", unitName, state, err)
	}
	return "", fmt.Errorf("systemctl is-active %s failed: %w", unitName, err)
}

func startLinux(unitName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancel()
	out, err := execCommand(ctx, "systemctl", "--user", "start", unitName).CombinedOutput()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("systemctl start failed: %w", ctxErr)
	}
	if err != nil {
		return fmt.Errorf("systemctl start failed: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func isSystemdUnitNotLoaded(err error, out string) bool {
	if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return false
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return false
	}
	if exitErr.ExitCode() == 5 {
		return true
	}
	lower := strings.ToLower(out)
	return strings.Contains(lower, "not loaded") ||
		strings.Contains(lower, "not found") ||
		strings.Contains(lower, "no such file or directory")
}

func stopLinux(unitName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancel()
	out, err := execCommand(ctx, "systemctl", "--user", "stop", unitName).CombinedOutput()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("systemctl stop failed: %w", ctxErr)
	}
	if err != nil {
		return fmt.Errorf("systemctl stop failed: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func uninstallLinux(unitName string, pathFn func() (string, error)) error {
	unitPath, err := pathFn()
	if err != nil {
		return err
	}
	if _, err := os.Stat(unitPath); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("stat unit %s: %w", unitPath, err)
	}

	if err := stopLinux(unitName); err != nil && !isSystemdUnitNotLoaded(err, err.Error()) {
		return err
	}

	ctxDisable, cancelDisable := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancelDisable()
	outDisable, errDisable := execCommand(ctxDisable, "systemctl", "--user", "disable", unitName).CombinedOutput()
	if ctxErr := ctxDisable.Err(); ctxErr != nil {
		return fmt.Errorf("systemctl disable %s failed: %w", unitName, ctxErr)
	}
	if errDisable != nil && !isSystemdUnitNotLoaded(errDisable, string(outDisable)) {
		return fmt.Errorf("systemctl disable %s failed: %s: %w", unitName, strings.TrimSpace(string(outDisable)), errDisable)
	}

	if err := os.Remove(unitPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove unit file: %w", err)
	}

	ctxReload, cancelReload := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancelReload()
	outReload, errReload := execCommand(ctxReload, "systemctl", "--user", "daemon-reload").CombinedOutput()
	if ctxErr := ctxReload.Err(); ctxErr != nil {
		return fmt.Errorf("systemctl daemon-reload failed after removing %s: %w", unitPath, ctxErr)
	}
	if errReload != nil {
		return fmt.Errorf("systemctl daemon-reload failed after removing %s: %s: %w", unitPath, strings.TrimSpace(string(outReload)), errReload)
	}
	return nil
}

// Install writes the systemd user unit file for the runner and reloads systemd.
func Install(binPath string, configDirs ...string) error {
	resolvedBin, err := resolveBinPath(binPath)
	if err != nil {
		return err
	}
	return installLinux(ServiceUnitName, unitPathFunc, GenerateLinuxUnit(resolvedBin, resolveWorkDir(configDirs...)))
}

// Status checks the status of the runner systemd service.
func Status() (string, error) {
	return statusLinux(ServiceUnitName, unitPathFunc)
}

// Start starts the runner systemd service.
func Start() error {
	return startLinux(ServiceUnitName)
}

// Stop stops the runner systemd service.
func Stop() error {
	return stopLinux(ServiceUnitName)
}

// Uninstall stops, disables, and removes the runner systemd unit file.
func Uninstall() error {
	return uninstallLinux(ServiceUnitName, unitPathFunc)
}

// InstallWeb writes the systemd user unit file for the web dashboard and reloads systemd.
func InstallWeb(binPath, configDir string, opts WebOptions) error {
	resolvedBin, err := resolveBinPath(binPath)
	if err != nil {
		return err
	}
	workDir := resolveWorkDir(configDir)
	content, err := GenerateLinuxWebUnit(resolvedBin, workDir, opts)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return fmt.Errorf("create web working directory: %w", err)
	}
	return installLinux(WebServiceUnitName, webUnitPathFunc, content)
}

// StatusWeb checks the status of the web dashboard systemd service.
func StatusWeb() (string, error) {
	return statusLinux(WebServiceUnitName, webUnitPathFunc)
}

// StartWeb starts the web dashboard systemd service.
func StartWeb() error {
	return startLinux(WebServiceUnitName)
}

// StopWeb stops the web dashboard systemd service.
func StopWeb() error {
	return stopLinux(WebServiceUnitName)
}

// UninstallWeb stops, disables, and removes the web dashboard systemd unit file.
func UninstallWeb() error {
	return uninstallLinux(WebServiceUnitName, webUnitPathFunc)
}
