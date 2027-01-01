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
	// TermuxRunnerServiceName is the runit service name for the runner daemon.
	TermuxRunnerServiceName = "actr-runner"
	// TermuxWebServiceName is the runit service name for the web dashboard.
	TermuxWebServiceName = "actr-web"
	termuxSVTimeout      = 10 * time.Second
)

type termuxExecFunc func(ctx context.Context, name string, args ...string) *exec.Cmd

func resolveTermuxSVBase(svdir, prefix string) (string, error) {
	if svdir = strings.TrimSpace(svdir); svdir != "" {
		return svdir, nil
	}
	if prefix = strings.TrimSpace(prefix); prefix != "" {
		return filepath.Join(prefix, "var", "service"), nil
	}
	return "", errors.New("cannot resolve Termux service directory: neither SVDIR nor PREFIX is set")
}

func resolveTermuxLogDir(prefix, svcName string) string {
	if prefix = strings.TrimSpace(prefix); prefix != "" {
		return filepath.Join(prefix, "var", "log", "sv", svcName)
	}
	return ""
}

// GenerateTermuxRunnerRunScript returns the runit run script for actr-runner on Termux.
func GenerateTermuxRunnerRunScript(binPath, workDir string) string {
	return fmt.Sprintf(`#!/bin/sh
if command -v termux-wake-lock >/dev/null 2>&1; then
  termux-wake-lock || true
fi
exec %s run --config-dir %s 2>&1
`, shellSingleQuote(binPath), shellSingleQuote(workDir))
}

// GenerateTermuxWebRunScript returns the runit run script for actr-web on Termux.
func GenerateTermuxWebRunScript(binPath, workDir string, opts WebOptions) (string, error) {
	norm, err := opts.Normalize()
	if err != nil {
		return "", err
	}
	args := webCLIArgs(workDir, norm)
	quoted := make([]string, 0, len(args)+1)
	quoted = append(quoted, shellSingleQuote(binPath))
	for _, arg := range args {
		quoted = append(quoted, shellSingleQuote(arg))
	}
	return fmt.Sprintf("#!/bin/sh\nexec %s 2>&1\n", strings.Join(quoted, " ")), nil
}

// GenerateTermuxLogRunScript returns the runit log/run script using svlogd.
func GenerateTermuxLogRunScript(logDir string) string {
	return fmt.Sprintf(`#!/bin/sh
mkdir -p %s
exec svlogd -tt %s
`, shellSingleQuote(logDir), shellSingleQuote(logDir))
}

func writeExecutableScript(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create service directory %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		return fmt.Errorf("write service script %s: %w", path, err)
	}
	if err := os.Chmod(path, 0o700); err != nil {
		return fmt.Errorf("chmod service script %s: %w", path, err)
	}
	return nil
}

func termuxInstallService(svBase, prefix, svcName, runScript string) error {
	svcDir := filepath.Join(svBase, svcName)
	if err := writeExecutableScript(filepath.Join(svcDir, "run"), runScript); err != nil {
		return err
	}
	if logDir := resolveTermuxLogDir(prefix, svcName); logDir != "" {
		if err := os.MkdirAll(logDir, 0o700); err != nil {
			return fmt.Errorf("create service log directory %s: %w", logDir, err)
		}
		if err := writeExecutableScript(filepath.Join(svcDir, "log", "run"), GenerateTermuxLogRunScript(logDir)); err != nil {
			return err
		}
	}
	return nil
}

func termuxSVCommand(svBase string, execFn termuxExecFunc, action, svcName string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), termuxSVTimeout)
	defer cancel()
	cmd := execFn(ctx, "sv", action, svcName)
	baseEnv := cmd.Env
	if len(baseEnv) == 0 {
		baseEnv = os.Environ()
	}
	cmd.Env = platform.SetEnvValue(baseEnv, "SVDIR", svBase)
	out, err := cmd.CombinedOutput()
	outStr := strings.TrimSpace(string(out))
	if ctxErr := ctx.Err(); ctxErr != nil {
		if err != nil {
			return outStr, fmt.Errorf("%w: %w", ctxErr, err)
		}
		return outStr, ctxErr
	}
	return outStr, err
}

func termuxStatusService(svBase string, execFn termuxExecFunc, svcName string) (string, error) {
	runPath := filepath.Join(svBase, svcName, "run")
	if _, err := os.Stat(runPath); errors.Is(err, os.ErrNotExist) {
		return "not installed", nil
	} else if err != nil {
		return "", fmt.Errorf("stat service script %s: %w", runPath, err)
	}
	out, err := termuxSVCommand(svBase, execFn, "status", svcName)
	if err == nil && strings.HasPrefix(out, "run:") {
		return "running", nil
	}
	var exitErr *exec.ExitError
	if (err == nil || errors.As(err, &exitErr)) &&
		(strings.HasPrefix(out, "down:") || strings.Contains(out, "unable to open supervise/ok")) {
		return "installed/stopped", nil
	}
	if err != nil {
		if out != "" {
			return "", fmt.Errorf("sv status %s failed: %s: %w", svcName, out, err)
		}
		return "", fmt.Errorf("sv status %s failed: %w", svcName, err)
	}
	return "", fmt.Errorf("unexpected sv status %s output: %q", svcName, out)
}

func termuxStartService(svBase string, execFn termuxExecFunc, svcName string) error {
	out, err := termuxSVCommand(svBase, execFn, "up", svcName)
	if err != nil {
		return fmt.Errorf("sv up %s failed: %s: %w", svcName, out, err)
	}
	return nil
}

func termuxStopService(svBase string, execFn termuxExecFunc, svcName string) error {
	out, err := termuxSVCommand(svBase, execFn, "down", svcName)
	if err != nil {
		return fmt.Errorf("sv down %s failed: %s: %w", svcName, out, err)
	}
	return nil
}

func isRunitNotSupervised(err error, out string) bool {
	if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return false
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(out))
	return strings.Contains(lower, "unable to open supervise/ok") ||
		strings.HasPrefix(lower, "down:") ||
		strings.Contains(lower, "\ndown:")
}

func termuxUninstallService(svBase string, execFn termuxExecFunc, svcName string) error {
	svcDir := filepath.Join(svBase, svcName)
	if _, err := os.Stat(svcDir); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("stat service directory %s: %w", svcDir, err)
	}
	if _, err := os.Stat(filepath.Join(svcDir, "run")); err == nil {
		if err := termuxStopService(svBase, execFn, svcName); err != nil {
			rawOut := strings.TrimPrefix(err.Error(), fmt.Sprintf("sv down %s failed: ", svcName))
			if !isRunitNotSupervised(err, rawOut) {
				return err
			}
		}
	}
	if err := os.RemoveAll(svcDir); err != nil {
		return fmt.Errorf("remove service directory %s: %w", svcDir, err)
	}
	return nil
}
