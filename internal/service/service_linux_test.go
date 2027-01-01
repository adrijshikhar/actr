//go:build linux && !android

package service

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestLinuxInstallAndStatus(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := unitPathFunc
	origExec := execCommand
	defer func() {
		unitPathFunc = origFunc
		execCommand = origExec
	}()

	fakeUnit := filepath.Join(tmpDir, "actr.service")
	unitPathFunc = func() (string, error) {
		return fakeUnit, nil
	}
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		for _, arg := range args {
			if arg == "is-active" {
				return exec.CommandContext(ctx, "sh", "-c", "echo inactive; exit 3")
			}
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

	// Install
	if err := Install("/usr/local/bin/actr"); err != nil {
		t.Fatalf("install failed: %v", err)
	}

	// Check file was written
	if _, err := os.Stat(fakeUnit); err != nil {
		t.Fatalf("unit file was not created: %v", err)
	}

	// Status after install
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
	if _, err := os.Stat(fakeUnit); !os.IsNotExist(err) {
		t.Fatalf("expected unit to be deleted after uninstall")
	}
}

func TestLinuxStatus_PropagatesManagerErrors(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := unitPathFunc
	origExec := execCommand
	defer func() {
		unitPathFunc = origFunc
		execCommand = origExec
	}()

	fakeUnit := filepath.Join(tmpDir, "actr.service")
	unitPathFunc = func() (string, error) { return fakeUnit, nil }
	if err := os.WriteFile(fakeUnit, []byte("[Unit]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "Failed to connect to bus: No medium found" >&2; exit 1`)
	}
	if _, err := Status(); err == nil {
		t.Fatal("expected error when systemctl fails with bus error")
	}

	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "/nonexistent/systemctl-missing")
	}
	if _, err := Status(); err == nil {
		t.Fatal("expected error when systemctl binary is missing")
	}
}

func TestLinuxUninstall_FailuresAndIdempotency(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := unitPathFunc
	origExec := execCommand
	defer func() {
		unitPathFunc = origFunc
		execCommand = origExec
	}()

	fakeUnit := filepath.Join(tmpDir, "actr.service")
	unitPathFunc = func() (string, error) { return fakeUnit, nil }

	// 1. Failed stop must preserve unit file.
	if err := os.WriteFile(fakeUnit, []byte("[Unit]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		for _, arg := range args {
			if arg == "stop" {
				return exec.CommandContext(ctx, "sh", "-c", `echo "Failed to connect to bus" >&2; exit 1`)
			}
		}
		return exec.CommandContext(ctx, "true")
	}
	if err := Uninstall(); err == nil {
		t.Fatal("expected error when systemctl stop fails")
	}
	if _, err := os.Stat(fakeUnit); err != nil {
		t.Fatalf("expected unit file to remain after failed stop: %v", err)
	}

	// 2. Failed disable must preserve unit file.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		for _, arg := range args {
			if arg == "disable" {
				return exec.CommandContext(ctx, "sh", "-c", `echo "Permission denied" >&2; exit 1`)
			}
		}
		return exec.CommandContext(ctx, "true")
	}
	if err := Uninstall(); err == nil {
		t.Fatal("expected error when systemctl disable fails")
	}
	if _, err := os.Stat(fakeUnit); err != nil {
		t.Fatalf("expected unit file to remain after failed disable: %v", err)
	}

	// 3. Failed daemon-reload propagates error after removing unit file.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		for _, arg := range args {
			if arg == "daemon-reload" {
				return exec.CommandContext(ctx, "sh", "-c", `echo "reload failed" >&2; exit 1`)
			}
		}
		return exec.CommandContext(ctx, "true")
	}
	if err := Uninstall(); err == nil {
		t.Fatal("expected error when daemon-reload fails")
	}

	// 4. Not-loaded unit during stop/disable still removes unit file cleanly.
	if err := os.WriteFile(fakeUnit, []byte("[Unit]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		for _, arg := range args {
			if arg == "stop" || arg == "disable" {
				return exec.CommandContext(ctx, "sh", "-c", `echo "Unit actr.service not loaded." >&2; exit 5`)
			}
		}
		return exec.CommandContext(ctx, "true")
	}
	if err := Uninstall(); err != nil {
		t.Fatalf("expected Uninstall to succeed for not-loaded unit, got: %v", err)
	}

	// 5. Repeated uninstall is idempotent without calling systemctl.
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		t.Fatal("systemctl should not be called when unit does not exist")
		return nil
	}
	if err := Uninstall(); err != nil {
		t.Fatalf("expected repeated Uninstall to be idempotent, got: %v", err)
	}
}

func TestLinuxInstallWeb_CreatesWorkDir0700(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := webUnitPathFunc
	origExec := execCommand
	defer func() {
		webUnitPathFunc = origFunc
		execCommand = origExec
	}()

	fakeUnit := filepath.Join(tmpDir, "systemd", "actr-web.service")
	webUnitPathFunc = func() (string, error) { return fakeUnit, nil }
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "true")
	}

	workDir := filepath.Join(tmpDir, "web-workdir")
	if err := InstallWeb("/usr/local/bin/actr", workDir, WebOptions{}); err != nil {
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
