//go:build linux && !android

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

	// 3. Failed daemon-reload restores unit file and propagates error.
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
	if _, err := os.Stat(fakeUnit); err != nil {
		t.Fatalf("expected unit file to be restored after failed daemon-reload: %v", err)
	}
	if matches, globErr := filepath.Glob(fakeUnit + ".uninstall-*.bak"); globErr != nil {
		t.Fatalf("glob backup files: %v", globErr)
	} else if len(matches) != 0 {
		t.Fatalf("expected backup unit file to be restored, found leftover backups: %v", matches)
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

	// 4b. Bus error with "No such file or directory" on stop or disable must NOT remove unit file.
	for _, failCmd := range []string{"stop", "disable"} {
		if err := os.WriteFile(fakeUnit, []byte("[Unit]\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
			for _, arg := range args {
				if arg == failCmd {
					return exec.CommandContext(ctx, "sh", "-c", `echo "Failed to connect to bus: No such file or directory" >&2; exit 1`)
				}
			}
			return exec.CommandContext(ctx, "true")
		}
		if err := Uninstall(); err == nil {
			t.Fatalf("expected Uninstall error when %s fails with bus error", failCmd)
		}
		if _, err := os.Stat(fakeUnit); err != nil {
			t.Fatalf("expected unit file to remain after %s bus error: %v", failCmd, err)
		}
	}
	if err := os.Remove(fakeUnit); err != nil {
		t.Fatal(err)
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

func TestLinuxUninstall_PreservesExistingBackupFile(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := unitPathFunc
	origExec := execCommand
	defer func() {
		unitPathFunc = origFunc
		execCommand = origExec
	}()

	fakeUnit := filepath.Join(tmpDir, "actr.service")
	unitPathFunc = func() (string, error) { return fakeUnit, nil }
	execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "true")
	}

	if err := os.WriteFile(fakeUnit, []byte("[Unit]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	preExistingBackup := fakeUnit + ".uninstall.bak"
	const sentinelContent = "pre-existing recovery backup\n"
	if err := os.WriteFile(preExistingBackup, []byte(sentinelContent), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Uninstall(); err != nil {
		t.Fatalf("Uninstall failed: %v", err)
	}
	if _, err := os.Stat(fakeUnit); !os.IsNotExist(err) {
		t.Fatalf("expected unit file to be deleted, stat err=%v", err)
	}
	if matches, err := filepath.Glob(fakeUnit + ".uninstall-*.bak"); err != nil {
		t.Fatalf("glob backup files: %v", err)
	} else if len(matches) != 0 {
		t.Fatalf("expected temporary uninstall backups to be removed, found: %v", matches)
	}
	gotBackup, err := os.ReadFile(preExistingBackup)
	if err != nil {
		t.Fatalf("expected pre-existing backup file to remain untouched: %v", err)
	}
	if string(gotBackup) != sentinelContent {
		t.Fatalf("expected pre-existing backup content %q, got %q", sentinelContent, string(gotBackup))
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

func TestLinuxStatus_StatesAndTimeouts(t *testing.T) {
	tmpDir := t.TempDir()
	origFunc := unitPathFunc
	origExec := execCommand
	origTimeout := defaultCommandTimeout
	defer func() {
		unitPathFunc = origFunc
		execCommand = origExec
		defaultCommandTimeout = origTimeout
	}()

	fakeUnit := filepath.Join(tmpDir, "actr.service")
	unitPathFunc = func() (string, error) { return fakeUnit, nil }
	if err := os.WriteFile(fakeUnit, []byte("[Unit]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name    string
		script  string
		want    string
		wantErr bool
	}{
		{name: "active exit 0", script: `echo "active"; exit 0`, want: "running"},
		{name: "reloading exit 0", script: `echo "reloading"; exit 0`, want: "running"},
		{name: "refreshing exit 0", script: `echo "refreshing"; exit 0`, want: "running"},
		{name: "inactive exit 3", script: `echo "inactive"; exit 3`, want: "installed/stopped"},
		{name: "failed exit 3", script: `echo "failed"; exit 3`, want: "installed/stopped"},
		{name: "deactivating exit 3", script: `echo "deactivating"; exit 3`, want: "stopping"},
		{name: "activating exit 3", script: `echo "activating"; exit 3`, want: "starting"},
		{name: "reloading exit 3 rejected", script: `echo "reloading"; exit 3`, wantErr: true},
		{name: "unknown exit 4", script: `echo "unknown"; exit 4`, want: "installed/stopped"},
		{name: "inactive exit 1 rejected", script: `echo "inactive"; exit 1`, wantErr: true},
		{name: "unknown exit 1 rejected", script: `echo "unknown"; exit 1`, wantErr: true},
		{name: "unexpected output exit 0 rejected", script: `echo "bogus"; exit 0`, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
				return exec.CommandContext(ctx, "sh", "-c", tc.script)
			}
			got, err := Status()
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got status=%q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("expected %q, got %q", tc.want, got)
			}
		})
	}

	t.Run("timeout with partial output returns error", func(t *testing.T) {
		defaultCommandTimeout = 40 * time.Millisecond
		execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
			return exec.CommandContext(ctx, "sh", "-c", `echo "inactive"; sleep 2`)
		}
		if _, err := Status(); err == nil {
			t.Fatal("expected timeout error")
		}
	})
}

func TestLinuxStop_GracefulWaitTimeoutAndPolling(t *testing.T) {
	if defaultStopTimeout < 30*time.Second {
		t.Fatalf("expected defaultStopTimeout >= 30s to allow 30s daemon drain, got %s", defaultStopTimeout)
	}

	tmpDir := t.TempDir()
	origFunc := unitPathFunc
	origExec := execCommand
	origStopTimeout := defaultStopTimeout
	origPollInterval := stopPollInterval
	defer func() {
		unitPathFunc = origFunc
		execCommand = origExec
		defaultStopTimeout = origStopTimeout
		stopPollInterval = origPollInterval
	}()

	fakeUnit := filepath.Join(tmpDir, "actr.service")
	unitPathFunc = func() (string, error) { return fakeUnit, nil }
	if err := os.WriteFile(fakeUnit, []byte("[Unit]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Run("active to deactivating to inactive polls until inactive", func(t *testing.T) {
		defaultStopTimeout = 500 * time.Millisecond
		stopPollInterval = 15 * time.Millisecond

		isActiveCalls := 0
		execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
			for _, arg := range args {
				if arg == "is-active" {
					isActiveCalls++
					switch isActiveCalls {
					case 1:
						return exec.CommandContext(ctx, "sh", "-c", `echo "active"; exit 0`)
					case 2, 3:
						return exec.CommandContext(ctx, "sh", "-c", `echo "deactivating"; exit 3`)
					default:
						return exec.CommandContext(ctx, "sh", "-c", `echo "inactive"; exit 3`)
					}
				}
			}
			return exec.CommandContext(ctx, "true")
		}

		if err := Stop(); err != nil {
			t.Fatalf("expected Stop() to poll through deactivating until inactive, got: %v", err)
		}
		if isActiveCalls < 4 {
			t.Fatalf("expected Stop() to poll systemctl is-active through deactivating to inactive (>=4 calls), got %d", isActiveCalls)
		}
	})

	t.Run("stop times out when unit remains deactivating", func(t *testing.T) {
		defaultStopTimeout = 60 * time.Millisecond
		stopPollInterval = 15 * time.Millisecond

		execCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
			for _, arg := range args {
				if arg == "is-active" {
					return exec.CommandContext(ctx, "sh", "-c", `echo "deactivating"; exit 3`)
				}
			}
			return exec.CommandContext(ctx, "true")
		}

		if err := Stop(); !errors.Is(err, ErrStopPending) {
			t.Fatalf("expected pending stop when unit remains deactivating, got %v", err)
		}
	})
}
