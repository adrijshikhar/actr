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
	ServiceUnitName    = "actr.service"
	WebServiceUnitName = "actr-web.service"
)

var (
	defaultCommandTimeout = 10 * time.Second
	unitPathFunc          = defaultUnitPath
	webUnitPathFunc       = defaultWebUnitPath
	execCommand           = platform.CommandContext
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
	ctx, cancel := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancel()
	status, _, err := statusLinuxContext(ctx, unitName, pathFn)
	return status, err
}

func statusLinuxContext(ctx context.Context, unitName string, pathFn func() (string, error)) (string, string, error) {
	unitPath, err := pathFn()
	if err != nil {
		return "", "", err
	}
	if _, err := os.Stat(unitPath); errors.Is(err, os.ErrNotExist) {
		return "not installed", "not installed", nil
	} else if err != nil {
		return "", "", fmt.Errorf("stat unit %s: %w", unitPath, err)
	}
	out, err := execCommand(ctx, "systemctl", "--user", "is-active", unitName).CombinedOutput()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", "", fmt.Errorf("systemctl is-active %s failed: %w", unitName, ctxErr)
	}
	state := strings.TrimSpace(string(out))
	if err == nil {
		switch state {
		case "active", "reloading", "refreshing":
			return "running", state, nil
		}
		return "", "", fmt.Errorf("unexpected systemctl is-active output for %s: %q", unitName, state)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		code := exitErr.ExitCode()
		switch state {
		case "inactive", "failed":
			if code == 3 {
				return "installed/stopped", state, nil
			}
		case "deactivating":
			if code == 3 {
				return "stopping", state, nil
			}
		case "activating":
			if code == 3 {
				return "starting", state, nil
			}
		case "unknown":
			if code == 4 {
				return "installed/stopped", state, nil
			}
		}
	}
	if state != "" {
		return "", "", fmt.Errorf("systemctl is-active %s failed: %s: %w", unitName, state, err)
	}
	return "", "", fmt.Errorf("systemctl is-active %s failed: %w", unitName, err)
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

func isSystemdUnitNotLoaded(ctx context.Context, unitName string, err error, out string) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return false
	}
	lower := strings.ToLower(out)
	for _, fatal := range []string{
		"failed to connect to bus",
		"connection refused",
		"permission denied",
		"system has not been booted with systemd",
	} {
		if strings.Contains(lower, fatal) {
			return false
		}
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return false
	}
	if exitErr.ExitCode() == 5 {
		return true
	}
	unitLower := strings.ToLower(unitName)
	return strings.Contains(lower, "unit "+unitLower+" not loaded") ||
		strings.Contains(lower, "unit "+unitLower+" could not be found") ||
		strings.Contains(lower, "unit file "+unitLower+" does not exist")
}

func stopLinuxContext(ctx context.Context, unitName string, wait bool) (string, error) {
	args := []string{"--user", "stop", unitName}
	if !wait {
		args = append(args, "--no-block")
	}
	out, err := execCommand(ctx, "systemctl", args...).CombinedOutput()
	outStr := strings.TrimSpace(string(out))
	if ctxErr := ctx.Err(); ctxErr != nil {
		return outStr, fmt.Errorf("systemctl stop failed: %w", ctxErr)
	}
	if err != nil {
		return outStr, fmt.Errorf("systemctl stop failed: %s: %w", outStr, err)
	}
	return outStr, nil
}

func stopLinux(unitName string, pathFn func() (string, error)) error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultStopTimeout)
	defer cancel()
	if _, err := stopLinuxContext(ctx, unitName, false); err != nil {
		return err
	}
	return waitForServiceStop(ctx, func(pollCtx context.Context) (string, error) {
		_, rawState, err := statusLinuxContext(pollCtx, unitName, pathFn)
		return rawState, err
	})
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

	ctxStop, cancelStop := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancelStop()
	if outStop, errStop := stopLinuxContext(ctxStop, unitName, true); errStop != nil && !isSystemdUnitNotLoaded(ctxStop, unitName, errStop, outStop) {
		return errStop
	}

	ctxDisable, cancelDisable := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancelDisable()
	outDisable, errDisable := execCommand(ctxDisable, "systemctl", "--user", "disable", unitName).CombinedOutput()
	if ctxErr := ctxDisable.Err(); ctxErr != nil {
		return fmt.Errorf("systemctl disable %s failed: %w", unitName, ctxErr)
	}
	if errDisable != nil && !isSystemdUnitNotLoaded(ctxDisable, unitName, errDisable, string(outDisable)) {
		return fmt.Errorf("systemctl disable %s failed: %s: %w", unitName, strings.TrimSpace(string(outDisable)), errDisable)
	}

	backupFile, err := os.CreateTemp(filepath.Dir(unitPath), filepath.Base(unitPath)+".uninstall-*.bak")
	if err != nil {
		return fmt.Errorf("create unit backup file: %w", err)
	}
	backupPath := backupFile.Name()
	if err := backupFile.Close(); err != nil {
		_ = os.Remove(backupPath)
		return fmt.Errorf("close unit backup file: %w", err)
	}
	if err := os.Rename(unitPath, backupPath); err != nil {
		_ = os.Remove(backupPath)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("stage unit file removal: %w", err)
	}

	ctxReload, cancelReload := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancelReload()
	outReload, errReload := execCommand(ctxReload, "systemctl", "--user", "daemon-reload").CombinedOutput()
	var reloadErr error
	if ctxErr := ctxReload.Err(); ctxErr != nil {
		reloadErr = fmt.Errorf("systemctl daemon-reload failed after removing %s: %w", unitPath, ctxErr)
	} else if errReload != nil {
		reloadErr = fmt.Errorf("systemctl daemon-reload failed after removing %s: %s: %w", unitPath, strings.TrimSpace(string(outReload)), errReload)
	}
	if reloadErr != nil {
		if restoreErr := os.Rename(backupPath, unitPath); restoreErr != nil {
			return fmt.Errorf("%w (also failed to restore %s: %w)", reloadErr, unitPath, restoreErr)
		}
		ctxRestore, cancelRestore := context.WithTimeout(context.Background(), defaultCommandTimeout)
		_ = execCommand(ctxRestore, "systemctl", "--user", "daemon-reload").Run()
		cancelRestore()
		return reloadErr
	}

	if err := os.Remove(backupPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove unit backup %s: %w", backupPath, err)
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

// RunnerConfigDir is the config folder of the installed runner service, "" when unknown.
func RunnerConfigDir() string {
	path, err := unitPathFunc()
	return configDirFromFile(path, err, linuxUnitConfigDir)
}

// Start starts the runner systemd service.
func Start() error {
	return startLinux(ServiceUnitName)
}

// Stop stops the runner systemd service and waits up to defaultStopTimeout for drain.
func Stop() error {
	return stopLinux(ServiceUnitName, unitPathFunc)
}

// Uninstall stops, disables, and removes the runner systemd unit file.
func Uninstall() error {
	return uninstallLinux(ServiceUnitName, unitPathFunc)
}

// InstallWeb writes the systemd user unit file for the web dashboard and reloads systemd.
func InstallWeb(binPath, configDir string, noOpen bool) error {
	resolvedBin, err := resolveBinPath(binPath)
	if err != nil {
		return err
	}
	workDir := resolveWorkDir(configDir)
	content := GenerateLinuxWebUnit(resolvedBin, workDir, noOpen)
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

// StopWeb stops the web dashboard systemd service and waits up to defaultStopTimeout for drain.
func StopWeb() error {
	return stopLinux(WebServiceUnitName, webUnitPathFunc)
}

// UninstallWeb stops, disables, and removes the web dashboard systemd unit file.
func UninstallWeb() error {
	return uninstallLinux(WebServiceUnitName, webUnitPathFunc)
}
