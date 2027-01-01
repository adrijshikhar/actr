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
	ServiceLabel          = "com.github.actr"
	WebServiceLabel       = "com.github.actr.web"
	defaultCommandTimeout = 10 * time.Second
)

var (
	plistPathFunc    = defaultPlistPath
	webPlistPathFunc = defaultWebPlistPath
	execCommand      = platform.CommandContext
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
	plistPath, err := pathFn()
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(plistPath); errors.Is(err, os.ErrNotExist) {
		return "not installed", nil
	} else if err != nil {
		return "", fmt.Errorf("stat plist %s: %w", plistPath, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancel()
	out, err := execCommand(ctx, "launchctl", "list", label).CombinedOutput()
	outStr := strings.TrimSpace(string(out))
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", fmt.Errorf("launchctl list %s failed: %w", label, ctxErr)
	}
	if err == nil {
		if len(out) > 0 && strings.Contains(outStr, `"PID" =`) {
			return "running", nil
		}
		return "installed/stopped", nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && (exitErr.ExitCode() == 113 || strings.Contains(outStr, "Could not find service")) {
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

func isLaunchdNotLoaded(err error) bool {
	if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return false
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return false
	}
	if exitErr.ExitCode() == 113 {
		return true
	}
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "could not find specified service") ||
		strings.Contains(lower, "could not find service") ||
		strings.Contains(lower, "not loaded") ||
		strings.Contains(lower, "no such process") ||
		strings.Contains(lower, "unload failed: 5: input/output error")
}

func stopLaunchd(pathFn func() (string, error)) error {
	plistPath, err := pathFn()
	if err != nil {
		return err
	}
	if _, err := os.Stat(plistPath); errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("service plist not found at %s: %w", plistPath, err)
	} else if err != nil {
		return fmt.Errorf("stat plist %s: %w", plistPath, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), defaultCommandTimeout)
	defer cancel()
	cmd := execCommand(ctx, "launchctl", "unload", plistPath)
	out, err := cmd.CombinedOutput()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("launchctl unload failed: %w", ctxErr)
	}
	if err != nil {
		return fmt.Errorf("launchctl unload failed: %s: %w", strings.TrimSpace(string(out)), err)
	}
	return nil
}

func uninstallLaunchd(pathFn func() (string, error)) error {
	plistPath, err := pathFn()
	if err != nil {
		return err
	}
	if _, err := os.Stat(plistPath); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("stat plist %s: %w", plistPath, err)
	}
	if err := stopLaunchd(pathFn); err != nil && !errors.Is(err, os.ErrNotExist) && !isLaunchdNotLoaded(err) {
		return err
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

// Start unloads any stale definition and loads the runner launchd agent.
func Start() error {
	return startLaunchd(plistPathFunc)
}

// Stop unloads the runner launchd agent.
func Stop() error {
	return stopLaunchd(plistPathFunc)
}

// Uninstall unloads and removes the runner launchd plist.
func Uninstall() error {
	return uninstallLaunchd(plistPathFunc)
}

// InstallWeb writes the launchd plist for the web dashboard service.
func InstallWeb(binPath, configDir string, opts WebOptions) error {
	resolvedBin, err := resolveBinPath(binPath)
	if err != nil {
		return err
	}
	workDir := resolveWorkDir(configDir)
	content, err := GenerateDarwinWebPlist(resolvedBin, workDir, opts)
	if err != nil {
		return err
	}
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

// StopWeb unloads the web dashboard launchd agent.
func StopWeb() error {
	return stopLaunchd(webPlistPathFunc)
}

// UninstallWeb unloads and removes the web dashboard launchd plist.
func UninstallWeb() error {
	return uninstallLaunchd(webPlistPathFunc)
}
