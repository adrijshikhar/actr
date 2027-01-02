//go:build darwin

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
	ServiceLabel    = "com.github.actr"
	WebServiceLabel = "com.github.actr.web"
)

var (
	defaultCommandTimeout = 10 * time.Second
	plistPathFunc         = defaultPlistPath
	webPlistPathFunc      = defaultWebPlistPath
	execCommand           = platform.CommandContext
)

func plistPathFor(label string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get user home directory: %w", err)
	}
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist"), nil
}

func defaultPlistPath() (string, error) {
	return plistPathFor(ServiceLabel)
}

func defaultWebPlistPath() (string, error) {
	return plistPathFor(WebServiceLabel)
}

func writePlist(plistPath, content string) error {
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o700); err != nil {
		return fmt.Errorf("create launchd directory: %w", err)
	}
	if err := os.WriteFile(plistPath, []byte(content), 0o600); err != nil {
		return fmt.Errorf("write launchd plist: %w", err)
	}
	return nil
}

func statusLaunchd(label string, pathFn func() (string, error)) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancel()
	return statusLaunchdContext(ctx, label, pathFn)
}

func statusLaunchdContext(ctx context.Context, label string, pathFn func() (string, error)) (string, error) {
	plistPath, err := pathFn()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(plistPath); errors.Is(err, os.ErrNotExist) {
		// An agent stays loaded and running when its plist is removed.
		out, err := execCommand(ctx, "launchctl", "list", label).CombinedOutput()
		if err == nil && strings.Contains(string(out), `"PID" =`) {
			return "running", nil
		}
		return "not installed", nil
	} else if err != nil {
		return "", fmt.Errorf("stat plist %s: %w", plistPath, err)
	}
	out, err := execCommand(ctx, "launchctl", "list", label).CombinedOutput()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", fmt.Errorf("launchctl list %s failed: %w", label, ctxErr)
	}
	outStr := strings.TrimSpace(string(out))
	if err == nil {
		if strings.Contains(outStr, `"PID" =`) {
			return "running", nil
		}
		if outStr != "" && strings.Contains(outStr, "Label") {
			return "installed/stopped", nil
		}
		return "", fmt.Errorf("unexpected launchctl list %s output: %q", label, outStr)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && isLaunchdExitNotFound(exitErr.ExitCode(), outStr) {
		return "installed/stopped", nil
	}
	if outStr != "" {
		return "", fmt.Errorf("launchctl list %s failed: %s: %w", label, outStr, err)
	}
	return "", fmt.Errorf("launchctl list %s failed: %w", label, err)
}

func startLaunchd(pathFn func() (string, error)) error {
	plistPath, err := pathFn()
	if err != nil {
		return err
	}
	if _, err := os.Stat(plistPath); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("service plist not found at %s (run install first)", plistPath)
	}
	// Best-effort unload so an updated plist (e.g. ProcessType changes) replaces any cached agent definition.
	unloadCtx, unloadCancel := context.WithTimeout(context.Background(), defaultCommandTimeout)
	_ = execCommand(unloadCtx, "launchctl", "unload", plistPath).Run()
	unloadCancel()

	ctx, cancel := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancel()
	cmd := execCommand(ctx, "launchctl", "load", "-w", plistPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl load failed: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func hasLaunchdFatalError(lower string) bool {
	for _, fatal := range []string{
		"permission denied",
		"operation not permitted",
		"timed out",
		"connection refused",
		"input/output error",
	} {
		if strings.Contains(lower, fatal) {
			return true
		}
	}
	return false
}

func isLaunchdExitNotFound(exitCode int, out string) bool {
	if exitCode != 113 {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(out))
	if hasLaunchdFatalError(lower) {
		return false
	}
	if lower == "" {
		return true
	}
	return strings.Contains(lower, "could not find specified service") ||
		strings.Contains(lower, "could not find service")
}

func isLaunchdNotLoaded(ctx context.Context, err error, out string) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return false
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return false
	}
	code := exitErr.ExitCode()
	if code < 0 {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(out))
	if hasLaunchdFatalError(lower) {
		return false
	}
	if lower == "" {
		return code == 113
	}
	if code == 113 {
		return strings.Contains(lower, "could not find specified service") ||
			strings.Contains(lower, "could not find service")
	}
	return strings.Contains(lower, "could not find specified service") ||
		strings.Contains(lower, "could not find service") ||
		strings.Contains(lower, "not loaded") ||
		strings.Contains(lower, "no such process")
}

func isLaunchdServiceAbsent(label string) bool {
	ctx, cancel := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancel()
	out, err := execCommand(ctx, "launchctl", "list", label).CombinedOutput()
	if ctx.Err() != nil || err == nil {
		return false
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return false
	}
	return isLaunchdExitNotFound(exitErr.ExitCode(), string(out))
}

func stopLaunchdContext(ctx context.Context, pathFn func() (string, error)) (string, error) {
	plistPath, err := pathFn()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(plistPath); errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("service plist not found at %s: %w", plistPath, err)
	} else if err != nil {
		return "", fmt.Errorf("stat plist %s: %w", plistPath, err)
	}
	cmd := execCommand(ctx, "launchctl", "unload", plistPath)
	out, err := cmd.CombinedOutput()
	outStr := strings.TrimSpace(string(out))
	if ctxErr := ctx.Err(); ctxErr != nil {
		return outStr, fmt.Errorf("launchctl unload failed: %w", ctxErr)
	}
	if err != nil {
		return outStr, fmt.Errorf("launchctl unload failed: %s: %w", outStr, err)
	}
	return outStr, nil
}

func stopLaunchd(label string, pathFn func() (string, error)) error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultStopTimeout)
	defer cancel()
	if _, err := stopLaunchdContext(ctx, pathFn); errors.Is(err, os.ErrNotExist) {
		// Without its plist a loaded agent can be removed only by its label.
		if execCommand(ctx, "launchctl", "remove", label).Run() != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	return waitForServiceStop(ctx, func(pollCtx context.Context) (string, error) {
		return statusLaunchdContext(pollCtx, label, pathFn)
	})
}

func uninstallLaunchd(label string, pathFn func() (string, error)) error {
	plistPath, err := pathFn()
	if err != nil {
		return err
	}
	if _, err := os.Stat(plistPath); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("stat plist %s: %w", plistPath, err)
	}
	ctxStop, cancelStop := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancelStop()
	if outStop, errStop := stopLaunchdContext(ctxStop, pathFn); errStop != nil && !errors.Is(errStop, os.ErrNotExist) && !isLaunchdNotLoaded(ctxStop, errStop, outStop) {
		if ctxStop.Err() == nil && strings.Contains(strings.ToLower(outStop), "unload failed: 5: input/output error") && isLaunchdServiceAbsent(label) {
			// launchctl unload on macOS can return 5: Input/output error when the job is already unloaded;
			// launchctl list confirmed the service is genuinely absent.
		} else {
			return errStop
		}
	}
	if err := os.Remove(plistPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove plist file: %w", err)
	}
	return nil
}

// Install writes the launchd plist for the runner service to LaunchAgents.
func Install(binPath string, configDirs ...string) error {
	resolvedBin, err := resolveBinPath(binPath)
	if err != nil {
		return err
	}
	plistPath, err := plistPathFunc()
	if err != nil {
		return err
	}
	return writePlist(plistPath, GenerateDarwinPlist(resolvedBin, resolveWorkDir(configDirs...)))
}

// Status checks the status of the runner launchd service.
func Status() (string, error) {
	return statusLaunchd(ServiceLabel, plistPathFunc)
}

// RunnerConfigDir is the config folder of the installed runner service, "" when unknown.
func RunnerConfigDir() string {
	path, err := plistPathFunc()
	return configDirFromFile(path, err, darwinPlistConfigDir)
}

// Start unloads any stale definition and loads the runner launchd agent.
func Start() error {
	return startLaunchd(plistPathFunc)
}

// Stop unloads the runner launchd agent and waits up to defaultStopTimeout for drain.
func Stop() error {
	return stopLaunchd(ServiceLabel, plistPathFunc)
}

// Uninstall unloads and removes the runner launchd plist.
func Uninstall() error {
	return uninstallLaunchd(ServiceLabel, plistPathFunc)
}

// InstallWeb writes the launchd plist for the web dashboard service.
func InstallWeb(binPath, configDir string, noOpen bool) error {
	resolvedBin, err := resolveBinPath(binPath)
	if err != nil {
		return err
	}
	workDir := resolveWorkDir(configDir)
	content := GenerateDarwinWebPlist(resolvedBin, workDir, noOpen)
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return fmt.Errorf("create web working directory: %w", err)
	}
	plistPath, err := webPlistPathFunc()
	if err != nil {
		return err
	}
	return writePlist(plistPath, content)
}

// StatusWeb checks the status of the web dashboard launchd service.
func StatusWeb() (string, error) {
	return statusLaunchd(WebServiceLabel, webPlistPathFunc)
}

// StartWeb unloads any stale definition and loads the web dashboard launchd agent.
func StartWeb() error {
	return startLaunchd(webPlistPathFunc)
}

// StopWeb unloads the web dashboard launchd agent and waits up to defaultStopTimeout for drain.
func StopWeb() error {
	return stopLaunchd(WebServiceLabel, webPlistPathFunc)
}

// UninstallWeb unloads and removes the web dashboard launchd plist.
func UninstallWeb() error {
	return uninstallLaunchd(WebServiceLabel, webPlistPathFunc)
}
