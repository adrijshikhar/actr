package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestServiceCommandHelp(t *testing.T) {
	var stdout, stderr bytes.Buffer
	ctx := context.Background()

	code := dispatchWithContext(ctx, []string{"runner", "--help"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 from runner --help, got %d. stderr: %s", code, stderr.String())
	}

	out := stdout.String()
	for _, sub := range []string{"status", "install", "start", "stop", "uninstall"} {
		if !strings.Contains(out, sub) {
			t.Errorf("expected subcommand %q in service help output, got: %s", sub, out)
		}
	}
}

func TestServiceStatusCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	ctx := context.Background()

	code := dispatchWithContext(ctx, []string{"runner", "status"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 from runner status, got %d. stderr: %s", code, stderr.String())
	}

	out := stdout.String()
	if !strings.Contains(out, "Service status:") {
		t.Errorf("expected 'Service status:' in output, got: %s", out)
	}
}

func TestServiceStart_UnregisteredNonInteractive(t *testing.T) {
	origIsTerminal := isTerminalFunc
	origStart := serviceStartFunc
	t.Cleanup(func() {
		isTerminalFunc = origIsTerminal
		serviceStartFunc = origStart
	})

	isTerminalFunc = func(fd uintptr) bool { return false }
	serviceStartCalled := false
	serviceStartFunc = func() error {
		serviceStartCalled = true
		return nil
	}

	tempDir := t.TempDir()
	t.Setenv("ACT_RUNNER_CONFIG_DIR", tempDir)

	var stdout, stderr bytes.Buffer
	ctx := context.Background()

	code := dispatchWithContext(ctx, []string{"runner", "start"}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero exit code when runner is not registered in non-interactive mode")
	}

	if serviceStartCalled {
		t.Fatalf("serviceStartFunc should not have been called when unconfigured")
	}

	combined := stdout.String() + "\n" + stderr.String()
	expectedErr := "runner is not registered; run 'actr register' first"
	if !strings.Contains(combined, expectedErr) {
		t.Fatalf("expected error %q, got: %s", expectedErr, combined)
	}
}

func TestServiceStart_UnregisteredInteractivePromptDecline(t *testing.T) {
	origIsTerminal := isTerminalFunc
	origStart := serviceStartFunc
	t.Cleanup(func() {
		isTerminalFunc = origIsTerminal
		serviceStartFunc = origStart
	})

	isTerminalFunc = func(fd uintptr) bool { return true }
	serviceStartCalled := false
	serviceStartFunc = func() error {
		serviceStartCalled = true
		return nil
	}

	tempDir := t.TempDir()
	t.Setenv("ACT_RUNNER_CONFIG_DIR", tempDir)

	var stdout, stderr bytes.Buffer
	ctx := context.Background()
	stdin := strings.NewReader("n\n")

	code := dispatchWithContextAndIn(ctx, stdin, []string{"runner", "start"}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero exit code when registration is declined")
	}

	if serviceStartCalled {
		t.Fatalf("serviceStartFunc should not have been called when registration was declined")
	}

	out := stdout.String()
	expectedPrompt := "Runner is not registered yet. Would you like to register now? [Y/n]"
	if !strings.Contains(out, expectedPrompt) {
		t.Fatalf("expected prompt %q in stdout, got: %s", expectedPrompt, out)
	}

	combined := out + "\n" + stderr.String()
	expectedErr := "runner is not registered; run 'actr register' first"
	if !strings.Contains(combined, expectedErr) {
		t.Fatalf("expected error %q, got: %s", expectedErr, combined)
	}
}

func TestServiceStart_UnregisteredInteractivePromptAccept(t *testing.T) {
	origIsTerminal := isTerminalFunc
	origStart := serviceStartFunc
	origRunRegister := runRegisterCmdFunc
	origServiceInstall := serviceInstallFunc
	origServiceStatus := serviceStatusFunc
	t.Cleanup(func() {
		isTerminalFunc = origIsTerminal
		serviceStartFunc = origStart
		serviceInstallFunc = origServiceInstall
		serviceStatusFunc = origServiceStatus
		runRegisterCmdFunc = origRunRegister
	})

	isTerminalFunc = func(fd uintptr) bool { return true }
	serviceStatusFunc = func() (string, error) {
		return "not installed", nil
	}
	serviceStartCalled := false
	serviceStartFunc = func() error {
		serviceStartCalled = true
		return nil
	}
	serviceInstallCalled := false
	serviceInstallFunc = func(bin string, configDirs ...string) error {
		serviceInstallCalled = true
		return nil
	}

	tempDir := t.TempDir()
	t.Setenv("ACT_RUNNER_CONFIG_DIR", tempDir)

	registerCalled := false
	runRegisterCmdFunc = func(cmd *cobra.Command, cfgDir ...string) error {
		registerCalled = true
		return os.WriteFile(filepath.Join(tempDir, ".runner"), []byte("{}"), 0600)
	}

	var stdout, stderr bytes.Buffer
	ctx := context.Background()
	stdin := strings.NewReader("y\n")

	code := dispatchWithContextAndIn(ctx, stdin, []string{"runner", "start"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 when registration accepted, got %d. stderr: %s", code, stderr.String())
	}

	if !registerCalled {
		t.Fatalf("expected registration command to be executed")
	}

	if !serviceInstallCalled {
		t.Fatalf("expected serviceInstallFunc to be executed after registration")
	}

	if !serviceStartCalled {
		t.Fatalf("expected serviceStartFunc to be executed after registration")
	}

	out := stdout.String()
	expectedPrompt := "Runner is not registered yet. Would you like to register now? [Y/n]"
	if !strings.Contains(out, expectedPrompt) {
		t.Fatalf("expected prompt %q in stdout, got: %s", expectedPrompt, out)
	}
	if !strings.Contains(out, "Service started successfully") {
		t.Fatalf("expected 'Service started successfully' in stdout, got: %s", out)
	}
}

func TestServiceStart_RegisteredProceeds(t *testing.T) {
	origStart := serviceStartFunc
	t.Cleanup(func() {
		serviceStartFunc = origStart
	})

	serviceStartCalled := false
	serviceStartFunc = func() error {
		serviceStartCalled = true
		return nil
	}

	tempDir := t.TempDir()
	t.Setenv("ACT_RUNNER_CONFIG_DIR", tempDir)
	if err := os.WriteFile(filepath.Join(tempDir, ".runner"), []byte("{}"), 0600); err != nil {
		t.Fatalf("write .runner: %v", err)
	}

	var stdout, stderr bytes.Buffer
	ctx := context.Background()

	code := dispatchWithContext(ctx, []string{"runner", "start"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 when already registered, got %d. stderr: %s", code, stderr.String())
	}

	if !serviceStartCalled {
		t.Fatalf("expected serviceStartFunc to be executed")
	}

	out := stdout.String()
	if strings.Contains(out, "Would you like to register now?") {
		t.Fatalf("did not expect registration prompt when already registered, got: %s", out)
	}
	if !strings.Contains(out, "Service started successfully") {
		t.Fatalf("expected 'Service started successfully' in stdout, got: %s", out)
	}
}

func TestServiceStatusCommand_ReturnsError(t *testing.T) {
	origStatus := serviceStatusFunc
	t.Cleanup(func() { serviceStatusFunc = origStatus })
	serviceStatusFunc = func() (string, error) {
		return "", errors.New("launchctl failed")
	}

	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"runner", "status"}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected non-zero exit code when service status fails")
	}
	if !strings.Contains(stderr.String(), "launchctl failed") {
		t.Fatalf("expected stderr to contain underlying error, got: %s", stderr.String())
	}
}

func TestServiceStart_WithConfigDirInstallsWithoutStatusCall(t *testing.T) {
	origStart := serviceStartFunc
	origInstall := serviceInstallFunc
	origStatus := serviceStatusFunc
	t.Cleanup(func() {
		serviceStartFunc = origStart
		serviceInstallFunc = origInstall
		serviceStatusFunc = origStatus
	})

	statusCalled := false
	serviceStatusFunc = func() (string, error) {
		statusCalled = true
		return "running", nil
	}
	installCalled := false
	serviceInstallFunc = func(bin string, configDirs ...string) error {
		installCalled = true
		return nil
	}
	startCalled := false
	serviceStartFunc = func() error {
		startCalled = true
		return nil
	}

	tempDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(tempDir, ".runner"), []byte("{}"), 0600); err != nil {
		t.Fatalf("write .runner: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"runner", "start", "--config-dir", tempDir}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0, got %d. stderr: %s", code, stderr.String())
	}
	if statusCalled {
		t.Fatalf("expected serviceStatusFunc not to be called when --config-dir is set on registered runner")
	}
	if !installCalled || !startCalled {
		t.Fatalf("expected install (%v) and start (%v) to be called", installCalled, startCalled)
	}
}

func TestRunnerCommandHelpAndStatus(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"runner", "--help"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 from runner --help, got %d. stderr: %s", code, stderr.String())
	}
	for _, sub := range []string{"status", "install", "start", "stop", "uninstall"} {
		if !strings.Contains(stdout.String(), sub) {
			t.Errorf("expected subcommand %q in runner help output, got: %s", sub, stdout.String())
		}
	}

	origStatus := serviceStatusFunc
	t.Cleanup(func() { serviceStatusFunc = origStatus })
	serviceStatusFunc = func() (string, error) {
		return "running", nil
	}
	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"runner", "status"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 from runner status, got %d. stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Service status: running") {
		t.Errorf("expected 'Service status: running' in output, got: %s", stdout.String())
	}
}

func TestRemovedServiceCommandSuggestsRunner(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := dispatchWithContext(context.Background(), []string{"service", "status"}, &stdout, &stderr)

	if code == 0 {
		t.Fatal("expected a failure for the removed command")
	}
	if out := stdout.String() + stderr.String(); !strings.Contains(out, "Did you mean this?\n\trunner") {
		t.Errorf("expected a suggestion of runner, got: %s", out)
	}
}
