//go:build darwin

package service

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestDarwinInstallAndStatus(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := plistPathFunc
	origExec := execCommand
	defer func() {
		plistPathFunc = origFunc
		execCommand = origExec
	}()

	fakePlist := filepath.Join(tmpDir, "com.github.actr.plist")
	plistPathFunc = func() (string, error) {
		return fakePlist, nil
	}
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if len(args) > 0 && args[0] == "list" {
			return exec.CommandContext(ctx, "sh", "-c", `echo "Could not find service" >&2; exit 113`)
		}
		return exec.CommandContext(ctx, "true")
	}

	// Status before install
	status, err := Status()
	if err != nil {
		t.Fatalf("unexpected error checking status: %v", err)
	}
	if status != "not installed" {
		t.Fatalf("expected 'not installed', got: %s", status)
	}

	// Install creates parent directory with 0700 permissions
	nestedDir := filepath.Join(tmpDir, "LaunchAgents")
	fakePlist = filepath.Join(nestedDir, "com.github.actr.plist")
	if err := Install("/usr/local/bin/actr"); err != nil {
		t.Fatalf("install failed: %v", err)
	}
	dirInfo, err := os.Stat(nestedDir)
	if err != nil {
		t.Fatalf("stat parent dir failed: %v", err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("expected parent dir perms 0700, got %o", dirInfo.Mode().Perm())
	}

	// Check file was written
	if _, err := os.Stat(fakePlist); err != nil {
		t.Fatalf("plist file was not created: %v", err)
	}

	// Status after install (not running since mock)
	status, err = Status()
	if err != nil {
		t.Fatalf("unexpected error checking status after install: %v", err)
	}
	if status != "installed/stopped" {
		t.Fatalf("expected 'installed/stopped', got: %s", status)
	}

	// Uninstall
	if err := Uninstall(); err != nil {
		t.Fatalf("uninstall failed: %v", err)
	}
	if _, err := os.Stat(fakePlist); !os.IsNotExist(err) {
		t.Fatalf("expected plist to be deleted after uninstall")
	}
}

func TestDarwinStatus_RunningAndStopped(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := plistPathFunc
	origExec := execCommand
	defer func() {
		plistPathFunc = origFunc
		execCommand = origExec
	}()

	fakePlist := filepath.Join(tmpDir, "com.github.actr.plist")
	plistPathFunc = func() (string, error) {
		return fakePlist, nil
	}
	if err := os.WriteFile(fakePlist, []byte("plist"), 0644); err != nil {
		t.Fatal(err)
	}

	// Mock execCommand to simulate running (with PID)
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "echo", "{\n\t\"PID\" = 12345;\n\t\"Label\" = \"com.github.actr\";\n}")
	}
	status, err := Status()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "running" {
		t.Fatalf("expected running, got %s", status)
	}

	// Mock execCommand to simulate stopped/crashed (without PID)
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "echo", "{\n\t\"LastExitStatus\" = 256;\n\t\"Label\" = \"com.github.actr\";\n}")
	}
	status, err = Status()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if status != "installed/stopped" {
		t.Fatalf("expected installed/stopped, got %s", status)
	}
}

func TestDarwinStart_UnloadsThenLoads(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := plistPathFunc
	origExec := execCommand
	defer func() {
		plistPathFunc = origFunc
		execCommand = origExec
	}()

	fakePlist := filepath.Join(tmpDir, "com.github.actr.plist")
	plistPathFunc = func() (string, error) {
		return fakePlist, nil
	}
	if err := os.WriteFile(fakePlist, []byte("<plist/>"), 0600); err != nil {
		t.Fatal(err)
	}

	var calls [][]string
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		calls = append(calls, append([]string{name}, args...))
		if len(args) > 0 && args[0] == "unload" {
			return exec.CommandContext(ctx, "false")
		}
		return exec.CommandContext(ctx, "true")
	}

	if err := Start(); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if len(calls) != 2 {
		t.Fatalf("expected 2 launchctl calls (unload + load), got %d: %v", len(calls), calls)
	}
	if calls[0][0] != "launchctl" || calls[0][1] != "unload" {
		t.Fatalf("expected first call to unload, got %v", calls[0])
	}
	if calls[1][0] != "launchctl" || calls[1][1] != "load" || calls[1][2] != "-w" {
		t.Fatalf("expected second call to load -w, got %v", calls[1])
	}
}

func TestDarwinStatus_PropagatesManagerErrors(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := plistPathFunc
	origExec := execCommand
	defer func() {
		plistPathFunc = origFunc
		execCommand = origExec
	}()

	fakePlist := filepath.Join(tmpDir, "com.github.actr.plist")
	plistPathFunc = func() (string, error) { return fakePlist, nil }
	if err := os.WriteFile(fakePlist, []byte("<plist/>"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Unexpected non-113 launchctl failure must return an error, not installed/stopped.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "Operation not permitted" >&2; exit 1`)
	}
	if _, err := Status(); err == nil {
		t.Fatal("expected error from failing launchctl list, got nil")
	}

	// Missing launchctl binary must return an error.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "/nonexistent/launchctl-missing-binary")
	}
	if _, err := Status(); err == nil {
		t.Fatal("expected error when launchctl binary is missing, got nil")
	}
}

func TestDarwinUninstall_ShutdownFailuresAndIdempotency(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := plistPathFunc
	origExec := execCommand
	defer func() {
		plistPathFunc = origFunc
		execCommand = origExec
	}()

	fakePlist := filepath.Join(tmpDir, "com.github.actr.plist")
	plistPathFunc = func() (string, error) { return fakePlist, nil }
	if err := os.WriteFile(fakePlist, []byte("<plist/>"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Genuine launchctl unload failure must preserve the plist file.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "Operation not permitted" >&2; exit 1`)
	}
	if err := Uninstall(); err == nil {
		t.Fatal("expected Uninstall error when launchctl unload fails")
	}
	if _, err := os.Stat(fakePlist); err != nil {
		t.Fatalf("expected plist to remain after failed unload, got stat err: %v", err)
	}

	// 2. "Not loaded" error (exit 113) is treated as ok and removes the plist.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "Could not find specified service" >&2; exit 113`)
	}
	if err := Uninstall(); err != nil {
		t.Fatalf("expected Uninstall to succeed when not loaded: %v", err)
	}
	if _, err := os.Stat(fakePlist); !os.IsNotExist(err) {
		t.Fatalf("expected plist to be removed after Uninstall, stat err=%v", err)
	}

	// 3. Repeated Uninstall when plist is gone is idempotent.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		t.Fatal("launchctl should not be called when plist does not exist")
		return nil
	}
	if err := Uninstall(); err != nil {
		t.Fatalf("expected repeated Uninstall to be idempotent, got: %v", err)
	}
}

func TestDarwinUninstall_InputOutputErrorChecksLaunchctlList(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := plistPathFunc
	origExec := execCommand
	defer func() {
		plistPathFunc = origFunc
		execCommand = origExec
	}()

	fakePlist := filepath.Join(tmpDir, "com.github.actr.plist")
	plistPathFunc = func() (string, error) { return fakePlist, nil }

	// 1. unload returns exit 5 Input/output error while launchctl list fails -> error and plist preserved.
	if err := os.WriteFile(fakePlist, []byte("<plist/>"), 0o600); err != nil {
		t.Fatal(err)
	}
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if len(args) > 0 && args[0] == "unload" {
			return exec.CommandContext(ctx, "sh", "-c", `echo "Unload failed: 5: Input/output error" >&2; exit 5`)
		}
		return exec.CommandContext(ctx, "sh", "-c", `echo "Operation not permitted" >&2; exit 1`)
	}
	if err := Uninstall(); err == nil {
		t.Fatal("expected error when launchctl unload returns EIO and list fails")
	}
	if _, err := os.Stat(fakePlist); err != nil {
		t.Fatalf("expected plist to remain when list fails: %v", err)
	}

	// 2. unload returns exit 5 Input/output error while launchctl list still shows PID -> error and plist preserved.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if len(args) > 0 && args[0] == "unload" {
			return exec.CommandContext(ctx, "sh", "-c", `echo "Unload failed: 5: Input/output error" >&2; exit 5`)
		}
		return exec.CommandContext(ctx, "echo", "{\n\t\"PID\" = 999;\n\t\"Label\" = \"com.github.actr\";\n}")
	}
	if err := Uninstall(); err == nil {
		t.Fatal("expected error when launchctl list still shows running PID")
	}
	if _, err := os.Stat(fakePlist); err != nil {
		t.Fatalf("expected plist to remain when service is still running: %v", err)
	}

	// 3. unload returns exit 5 Input/output error while launchctl list returns exit 113 -> idempotent success and plist removed.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if len(args) > 0 && args[0] == "unload" {
			return exec.CommandContext(ctx, "sh", "-c", `echo "Unload failed: 5: Input/output error" >&2; exit 5`)
		}
		return exec.CommandContext(ctx, "sh", "-c", `echo "Could not find service" >&2; exit 113`)
	}
	if err := Uninstall(); err != nil {
		t.Fatalf("expected Uninstall to succeed when list confirms exit 113, got: %v", err)
	}
	if _, err := os.Stat(fakePlist); !os.IsNotExist(err) {
		t.Fatalf("expected plist to be removed, stat err=%v", err)
	}
}

func TestDarwinStatus_MalformedAndTimeout(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := plistPathFunc
	origExec := execCommand
	origTimeout := defaultCommandTimeout
	defer func() {
		plistPathFunc = origFunc
		execCommand = origExec
		defaultCommandTimeout = origTimeout
	}()

	fakePlist := filepath.Join(tmpDir, "com.github.actr.plist")
	plistPathFunc = func() (string, error) { return fakePlist, nil }
	if err := os.WriteFile(fakePlist, []byte("<plist/>"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Empty output on exit 0 -> error.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "true")
	}
	if _, err := Status(); err == nil {
		t.Fatal("expected error for empty launchctl list output")
	}

	// Unexpected output without Label or PID on exit 0 -> error.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "echo", "unexpected output")
	}
	if _, err := Status(); err == nil {
		t.Fatal("expected error for malformed launchctl list output")
	}

	// Timeout with partial output -> error.
	defaultCommandTimeout = 40 * time.Millisecond
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "\"PID\" = 123;"; sleep 2`)
	}
	if _, err := Status(); err == nil {
		t.Fatal("expected timeout error from Status")
	}
}

func TestDarwinInstallWeb_CreatesWorkDir0700(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := webPlistPathFunc
	defer func() { webPlistPathFunc = origFunc }()

	fakePlist := filepath.Join(tmpDir, "LaunchAgents", "com.github.actr.web.plist")
	webPlistPathFunc = func() (string, error) { return fakePlist, nil }

	workDir := filepath.Join(tmpDir, "web-workdir")
	if err := InstallWeb("/usr/local/bin/actr", workDir, false); err != nil {
		t.Fatalf("InstallWeb failed: %v", err)
	}
	info, err := os.Stat(workDir)
	if err != nil {
		t.Fatalf("expected workDir to be created: %v", err)
	}
	if info.Mode().Perm() != 0o700 {
		t.Fatalf("expected workDir perms 0700, got %o", info.Mode().Perm())
	}
}

func TestDarwin_StrictExitCodeAndOutputPairing(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := plistPathFunc
	origExec := execCommand
	defer func() {
		plistPathFunc = origFunc
		execCommand = origExec
	}()

	fakePlist := filepath.Join(tmpDir, "com.github.actr.plist")
	plistPathFunc = func() (string, error) { return fakePlist, nil }

	t.Run("status rejects exit 113 with contradictory output", func(t *testing.T) {
		if err := os.WriteFile(fakePlist, []byte("<plist/>"), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, script := range []string{
			`echo "Permission denied" >&2; exit 113`,
			`echo "Operation timed out" >&2; exit 113`,
			`echo "Permission denied: could not find service" >&2; exit 113`,
			`echo "unexpected failure" >&2; exit 113`,
			`echo "Could not find service" >&2; kill -KILL $$`,
		} {
			execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
				return exec.CommandContext(ctx, "sh", "-c", script)
			}
			if status, err := Status(); err == nil {
				t.Fatalf("expected error for %q, got status=%q", script, status)
			}
		}

		execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
			return exec.CommandContext(ctx, "sh", "-c", `exit 113`)
		}
		status, err := Status()
		if err != nil {
			t.Fatalf("expected exit 113 with empty output to succeed, got: %v", err)
		}
		if status != "installed/stopped" {
			t.Fatalf("expected installed/stopped, got %q", status)
		}
	})

	t.Run("uninstall rejects exit 113 with contradictory output and preserves plist", func(t *testing.T) {
		for _, script := range []string{
			`echo "Permission denied" >&2; exit 113`,
			`echo "Operation timed out" >&2; exit 113`,
			`echo "unexpected error" >&2; exit 113`,
			`echo "not loaded" >&2; exit 113`,
			`echo "Could not find specified service" >&2; kill -KILL $$`,
		} {
			if err := os.WriteFile(fakePlist, []byte("<plist/>"), 0o600); err != nil {
				t.Fatal(err)
			}
			execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
				return exec.CommandContext(ctx, "sh", "-c", script)
			}
			if err := Uninstall(); err == nil {
				t.Fatalf("expected Uninstall error for %q", script)
			}
			if _, err := os.Stat(fakePlist); err != nil {
				t.Fatalf("expected plist to remain for %q: %v", script, err)
			}
		}

		execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
			return exec.CommandContext(ctx, "sh", "-c", `exit 113`)
		}
		if err := Uninstall(); err != nil {
			t.Fatalf("expected Uninstall to succeed for exit 113 with empty output: %v", err)
		}
		if _, err := os.Stat(fakePlist); !os.IsNotExist(err) {
			t.Fatalf("expected plist to be removed, stat err=%v", err)
		}
	})

	t.Run("isLaunchdExitNotFound rejects unsupported exit codes", func(t *testing.T) {
		if isLaunchdExitNotFound(42, "Could not find service") {
			t.Fatal("expected isLaunchdExitNotFound(42, \"Could not find service\") to return false")
		}
		if !isLaunchdExitNotFound(113, "Could not find service") {
			t.Fatal("expected isLaunchdExitNotFound(113, \"Could not find service\") to return true")
		}
	})

	t.Run("uninstall EIO rejects list exit 113 with contradictory output", func(t *testing.T) {
		if err := os.WriteFile(fakePlist, []byte("<plist/>"), 0o600); err != nil {
			t.Fatal(err)
		}
		execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
			if len(args) > 0 && args[0] == "unload" {
				return exec.CommandContext(ctx, "sh", "-c", `echo "Unload failed: 5: Input/output error" >&2; exit 5`)
			}
			return exec.CommandContext(ctx, "sh", "-c", `echo "Permission denied" >&2; exit 113`)
		}
		if err := Uninstall(); err == nil {
			t.Fatal("expected error when launchctl list exits 113 with Permission denied")
		}
		if _, err := os.Stat(fakePlist); err != nil {
			t.Fatalf("expected plist to remain: %v", err)
		}
	})
}

func TestDarwinStop_GracefulWaitTimeoutAndPolling(t *testing.T) {
	if defaultStopTimeout < 30*time.Second {
		t.Fatalf("expected defaultStopTimeout >= 30s to allow 30s daemon drain, got %s", defaultStopTimeout)
	}

	tmpDir := t.TempDir()
	origFunc := plistPathFunc
	origExec := execCommand
	origStopTimeout := defaultStopTimeout
	origPollInterval := stopPollInterval
	defer func() {
		plistPathFunc = origFunc
		execCommand = origExec
		defaultStopTimeout = origStopTimeout
		stopPollInterval = origPollInterval
	}()

	fakePlist := filepath.Join(tmpDir, "com.github.actr.plist")
	plistPathFunc = func() (string, error) { return fakePlist, nil }
	if err := os.WriteFile(fakePlist, []byte("<plist/>"), 0o600); err != nil {
		t.Fatal(err)
	}

	defaultStopTimeout = 500 * time.Millisecond
	stopPollInterval = 15 * time.Millisecond

	listCalls := 0
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if len(args) > 0 && args[0] == "unload" {
			return exec.CommandContext(ctx, "true")
		}
		if len(args) > 0 && args[0] == "list" {
			listCalls++
			if listCalls < 3 {
				return exec.CommandContext(ctx, "echo", "{\n\t\"PID\" = 4242;\n\t\"Label\" = \"com.github.actr\";\n}")
			}
			return exec.CommandContext(ctx, "sh", "-c", `echo "Could not find service" >&2; exit 113`)
		}
		return exec.CommandContext(ctx, "true")
	}

	if err := Stop(); err != nil {
		t.Fatalf("expected Stop() to poll until service stopped, got: %v", err)
	}
	if listCalls < 3 {
		t.Fatalf("expected Stop() to poll launchctl list at least 3 times, got %d", listCalls)
	}

	t.Run("stop times out when service remains running", func(t *testing.T) {
		defaultStopTimeout = 60 * time.Millisecond
		stopPollInterval = 15 * time.Millisecond
		execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
			if len(args) > 0 && args[0] == "unload" {
				return exec.CommandContext(ctx, "true")
			}
			return exec.CommandContext(ctx, "echo", "{\n\t\"PID\" = 4242;\n\t\"Label\" = \"com.github.actr\";\n}")
		}
		err := Stop()
		if !errors.Is(err, ErrStopPending) {
			t.Fatalf("expected pending stop when service stays running, got %v", err)
		}
	})
}

func TestDarwinStatus_ActiveWithoutPlist(t *testing.T) {
	origFunc, origExec := plistPathFunc, execCommand
	defer func() { plistPathFunc, execCommand = origFunc, origExec }()
	missing := filepath.Join(t.TempDir(), "gone.plist")
	plistPathFunc = func() (string, error) { return missing, nil }
	execCommand = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "echo", "{\n\t\"PID\" = 12345;\n\t\"Label\" = \"com.github.actr\";\n}")
	}
	if status, err := Status(); err != nil || status != "running" {
		t.Fatalf("got %q, %v; want running", status, err)
	}
}

func TestDarwinStop_ActiveWithoutPlist(t *testing.T) {
	origFunc, origExec := plistPathFunc, execCommand
	defer func() { plistPathFunc, execCommand = origFunc, origExec }()
	missing := filepath.Join(t.TempDir(), "gone.plist")
	plistPathFunc = func() (string, error) { return missing, nil }
	loaded := true
	execCommand = func(ctx context.Context, _ string, args ...string) *exec.Cmd {
		if !loaded {
			return exec.CommandContext(ctx, "false")
		}
		if args[0] == "remove" {
			loaded = args[1] != ServiceLabel
		}
		return exec.CommandContext(ctx, "echo", "\"PID\" = 12345;")
	}
	if err := Stop(); err != nil || loaded {
		t.Fatalf("got %v, still loaded %v; want the agent removed", err, loaded)
	}
	if err := Stop(); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("got %v; want the missing plist when nothing is loaded", err)
	}
}
