package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/platform"
)

const (
	// TermuxRunnerServiceName is the runit service name for the runner daemon.
	TermuxRunnerServiceName = "actr-runner"
	// TermuxWebServiceName is the runit service name for the web dashboard.
	TermuxWebServiceName = "actr-web"
)

var (
	termuxSVTimeout  = 10 * time.Second
	termuxStartRetry = 500 * time.Millisecond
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

// termuxWebLogPath is the svlogd folder of the dashboard; without PREFIX there is none.
func termuxWebLogPath(prefix, configDir string) string {
	if dir := resolveTermuxLogDir(prefix, TermuxWebServiceName); dir != "" {
		return dir
	}
	return filepath.Join(configDir, "web.log")
}

// GenerateTermuxRunnerRunScript returns the runit run script for actr-runner on Termux.
func GenerateTermuxRunnerRunScript(binPath, workDir string) string {
	return fmt.Sprintf(`#!/bin/sh
if command -v termux-wake-lock >/dev/null 2>&1; then
  termux-wake-lock || true
fi
exec %s run --config-dir %s 2>&1
`, ShellQuote(binPath), ShellQuote(workDir))
}

// GenerateTermuxWebRunScript returns the runit run script for actr-web on Termux.
func GenerateTermuxWebRunScript(binPath, workDir string) string {
	args := WebCLIArgs(workDir)
	quoted := make([]string, 0, len(args)+1)
	quoted = append(quoted, ShellQuote(binPath))
	for _, arg := range args {
		quoted = append(quoted, ShellQuote(arg))
	}
	return fmt.Sprintf("#!/bin/sh\nexec %s 2>&1\n", strings.Join(quoted, " "))
}

// GenerateTermuxLogRunScript returns the runit log/run script using svlogd.
func GenerateTermuxLogRunScript(logDir string) string {
	return fmt.Sprintf(`#!/bin/sh
mkdir -p %s
exec svlogd -tt %s
`, ShellQuote(logDir), ShellQuote(logDir))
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
	runPath := filepath.Join(svcDir, "run")
	// runsvdir starts a new service folder within seconds; "down" holds it until the first start.
	if _, err := os.Stat(runPath); errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(svcDir, 0o700); err != nil {
			return fmt.Errorf("create service directory %s: %w", svcDir, err)
		}
		if err := os.WriteFile(filepath.Join(svcDir, "down"), nil, 0o600); err != nil {
			return fmt.Errorf("write down file of %s: %w", svcName, err)
		}
	} else if err != nil {
		return fmt.Errorf("stat service script %s: %w", runPath, err)
	}
	if logDir := resolveTermuxLogDir(prefix, svcName); logDir != "" {
		if err := os.MkdirAll(logDir, 0o700); err != nil {
			return fmt.Errorf("create service log directory %s: %w", logDir, err)
		}
		if err := writeExecutableScript(filepath.Join(svcDir, "log", "run"), GenerateTermuxLogRunScript(logDir)); err != nil {
			return err
		}
	}
	return writeExecutableScript(runPath, runScript)
}

func termuxSVCommand(ctx context.Context, svBase string, execFn termuxExecFunc, args ...string) (string, error) {
	cmd := execFn(ctx, "sv", args...)
	baseEnv := cmd.Env
	if len(baseEnv) == 0 {
		baseEnv = os.Environ()
	}
	cmd.Env = platform.SetEnvValue(baseEnv, "SVDIR", svBase)
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func isRunitMissingSupervise(err error, out string) bool {
	lower := strings.ToLower(strings.TrimSpace(out))
	for _, fatal := range []string{
		"fatal:",
		"fail:",
		"permission denied",
		"operation not permitted",
		"input/output error",
		"timed out",
		"unable to change to service directory",
	} {
		if strings.Contains(lower, fatal) {
			return false
		}
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		return false
	}
	return strings.Contains(lower, "unable to open supervise/ok: file does not exist") ||
		strings.Contains(lower, "unable to open supervise/ok: no such file or directory")
}

func termuxStatusService(svBase string, execFn termuxExecFunc, svcName string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), termuxSVTimeout)
	defer cancel()
	return termuxStatusServiceContext(ctx, svBase, execFn, svcName)
}

func termuxStatusServiceContext(ctx context.Context, svBase string, execFn termuxExecFunc, svcName string) (string, error) {
	runPath := filepath.Join(svBase, svcName, "run")
	if _, err := os.Stat(runPath); errors.Is(err, os.ErrNotExist) {
		return "not installed", nil
	} else if err != nil {
		return "", fmt.Errorf("stat service script %s: %w", runPath, err)
	}
	out, err := termuxSVCommand(ctx, svBase, execFn, "status", svcName)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", fmt.Errorf("sv status %s failed: %w", svcName, ctxErr)
	}
	if err == nil {
		if strings.HasPrefix(out, "run:") {
			return "running", nil
		}
		if strings.HasPrefix(out, "down:") {
			return "installed/stopped", nil
		}
		return "", fmt.Errorf("unexpected sv status %s output: %q", svcName, out)
	}
	if isRunitMissingSupervise(err, out) {
		return "installed/stopped", nil
	}
	if out != "" {
		return "", fmt.Errorf("sv status %s failed: %s: %w", svcName, out, err)
	}
	return "", fmt.Errorf("sv status %s failed: %w", svcName, err)
}

func termuxStartService(svBase string, execFn termuxExecFunc, svcName string) error {
	// Without "down" the service also comes back after a reboot.
	if err := os.Remove(filepath.Join(svBase, svcName, "down")); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove down file of %s: %w", svcName, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), termuxSVTimeout)
	defer cancel()
	out, err := termuxSVCommand(ctx, svBase, execFn, "up", svcName)
	// runsvdir needs some seconds to see a new service folder.
	for ctx.Err() == nil && isRunitMissingSupervise(err, out) {
		select {
		case <-ctx.Done():
		case <-time.After(termuxStartRetry):
			out, err = termuxSVCommand(ctx, svBase, execFn, "up", svcName)
		}
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("sv up %s failed: %w", svcName, ctxErr)
	}
	if err != nil {
		return fmt.Errorf("sv up %s failed: %s: %w", svcName, out, err)
	}
	return nil
}

func termuxStopService(svBase string, execFn termuxExecFunc, svcName string) error {
	ctx, cancel := context.WithTimeout(context.Background(), defaultStopTimeout)
	defer cancel()
	waitSecs := int(math.Ceil(defaultStopTimeout.Seconds()))
	if waitSecs < 1 {
		waitSecs = 1
	}
	out, err := termuxSVCommand(ctx, svBase, execFn, "-w", strconv.Itoa(waitSecs), "down", svcName)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return fmt.Errorf("%w: sv down %s: %w", ErrStopPending, svcName, ctxErr)
	}
	if strings.HasPrefix(out, "timeout:") {
		return fmt.Errorf("%w: sv down %s: %s", ErrStopPending, svcName, out)
	}
	if err != nil {
		return fmt.Errorf("sv down %s failed: %s: %w", svcName, out, err)
	}
	return waitForServiceStop(ctx, func(pollCtx context.Context) (string, error) {
		return termuxStatusServiceContext(pollCtx, svBase, execFn, svcName)
	})
}

func isRunitNotSupervised(ctx context.Context, err error, out string) bool {
	if ctx != nil && ctx.Err() != nil {
		return false
	}
	if err == nil || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return false
	}
	return isRunitMissingSupervise(err, out)
}

func termuxUninstallService(svBase string, execFn termuxExecFunc, svcName string) error {
	svcDir := filepath.Join(svBase, svcName)
	if _, err := os.Stat(svcDir); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return fmt.Errorf("stat service directory %s: %w", svcDir, err)
	}
	runPath := filepath.Join(svcDir, "run")
	if _, err := os.Stat(runPath); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), termuxSVTimeout)
		defer cancel()
		out, errStop := termuxSVCommand(ctx, svBase, execFn, "down", svcName)
		if ctxErr := ctx.Err(); ctxErr != nil {
			return fmt.Errorf("sv down %s failed: %w", svcName, ctxErr)
		}
		if errStop != nil && !isRunitNotSupervised(ctx, errStop, out) {
			return fmt.Errorf("sv down %s failed: %s: %w", svcName, out, errStop)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("stat service script %s: %w", runPath, err)
	}
	if err := os.RemoveAll(svcDir); err != nil {
		return fmt.Errorf("remove service directory %s: %w", svcDir, err)
	}
	return nil
}
