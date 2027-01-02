package service

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGenerateTermuxRunnerRunScript(t *testing.T) {
	binPath := "/data/data/com.termux/files/home/my 'bin'/actr"
	workDir := "/data/data/com.termux/files/home/my 'work' dir/.actr"

	script := GenerateTermuxRunnerRunScript(binPath, workDir)

	if !strings.HasPrefix(script, "#!/bin/sh\n") {
		t.Fatalf("expected #!/bin/sh header, got: %q", script)
	}
	if !strings.Contains(script, "termux-wake-lock") {
		t.Fatalf("expected termux-wake-lock handling in script, got: %q", script)
	}
	expectedExec := `exec '/data/data/com.termux/files/home/my '\''bin'\''/actr' run --config-dir '/data/data/com.termux/files/home/my '\''work'\'' dir/.actr' 2>&1`
	if !strings.Contains(script, expectedExec) {
		t.Fatalf("expected %q in script, got:\n%s", expectedExec, script)
	}
}

func TestGenerateTermuxWebRunScript(t *testing.T) {
	binPath := "/data/data/com.termux/files/home/my 'bin'/actr"
	workDir := "/data/data/com.termux/files/home/my 'work' dir/.actr"

	script := GenerateTermuxWebRunScript(binPath, workDir)

	if !strings.HasPrefix(script, "#!/bin/sh\n") {
		t.Fatalf("expected #!/bin/sh header, got: %q", script)
	}
	for _, want := range []string{
		`'/data/data/com.termux/files/home/my '\''bin'\''/actr'`,
		`'web'`,
		`'--managed'`,
		`'--config-dir'`,
		`'/data/data/com.termux/files/home/my '\''work'\'' dir/.actr'`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("expected %s in web run script, got:\n%s", want, script)
		}
	}
	for _, forbidden := range []string{"--host", "--port"} {
		if strings.Contains(script, forbidden) {
			t.Errorf("web run script must never contain %q, got:\n%s", forbidden, script)
		}
	}
}

func TestResolveTermuxSVBase(t *testing.T) {
	t.Run("SVDIR preferred over PREFIX", func(t *testing.T) {
		got, err := resolveTermuxSVBase("/custom/sv", "/data/data/com.termux/files/usr")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got != "/custom/sv" {
			t.Fatalf("expected /custom/sv, got %q", got)
		}
	})

	t.Run("fallback to PREFIX/var/service", func(t *testing.T) {
		got, err := resolveTermuxSVBase("   ", "/data/data/com.termux/files/usr")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := filepath.Join("/data/data/com.termux/files/usr", "var", "service")
		if got != want {
			t.Fatalf("expected %q, got %q", want, got)
		}
	})

	t.Run("error when neither set", func(t *testing.T) {
		if _, err := resolveTermuxSVBase("", "  "); err == nil {
			t.Fatal("expected error when neither SVDIR nor PREFIX is set")
		}
	})
}

func TestRunitHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	args := os.Args
	idx := -1
	for i, arg := range args {
		if arg == "--" {
			idx = i
			break
		}
	}
	if idx == -1 || len(args) <= idx+1 {
		fmt.Fprintln(os.Stderr, "missing command args")
		os.Exit(2)
	}
	cmdArgs := args[idx+1:]
	if wantSVDir := os.Getenv("ACTR_TEST_EXPECT_SVDIR"); wantSVDir != "" {
		if gotSVDir := os.Getenv("SVDIR"); gotSVDir != wantSVDir {
			fmt.Fprintf(os.Stderr, "expected SVDIR=%q, got %q\n", wantSVDir, gotSVDir)
			os.Exit(3)
		}
	}
	if recFile := os.Getenv("ACTR_TEST_RECORD_FILE"); recFile != "" {
		f, err := os.OpenFile(recFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
		if err == nil {
			_, _ = fmt.Fprintln(f, strings.Join(cmdArgs, " "))
			_ = f.Close()
		}
	}
	if len(cmdArgs) >= 3 && cmdArgs[0] == "sv" && cmdArgs[1] == "status" {
		fmt.Println(os.Getenv("ACTR_TEST_SV_STATUS"))
	}
	if os.Getenv("ACTR_TEST_SV_FAIL") == "1" {
		os.Exit(1)
	}
	os.Exit(0)
}

func TestTermuxServiceLifecycle(t *testing.T) {
	webScript := GenerateTermuxWebRunScript("/usr/bin/actr", "/tmp/actr-cfg")

	cases := []struct {
		svcName string
		script  string
	}{
		{
			svcName: TermuxRunnerServiceName,
			script:  GenerateTermuxRunnerRunScript("/usr/bin/actr", "/tmp/actr-cfg"),
		},
		{
			svcName: TermuxWebServiceName,
			script:  webScript,
		},
	}

	for _, tc := range cases {
		t.Run(tc.svcName, func(t *testing.T) {
			tmpRoot := t.TempDir()
			svBase := filepath.Join(tmpRoot, "sv")
			prefix := filepath.Join(tmpRoot, "usr")
			recordFile := filepath.Join(tmpRoot, "sv-calls.log")

			svStatusOut := "down: " + tc.svcName + ": 0s"
			fakeExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
				cmdArgs := append([]string{"-test.run=TestRunitHelperProcess", "--", name}, args...)
				cmd := exec.CommandContext(ctx, os.Args[0], cmdArgs...)
				cmd.Env = append(os.Environ(),
					"GO_WANT_HELPER_PROCESS=1",
					"ACTR_TEST_EXPECT_SVDIR="+svBase,
					"ACTR_TEST_RECORD_FILE="+recordFile,
					"ACTR_TEST_SV_STATUS="+svStatusOut,
				)
				return cmd
			}

			// 1. Not installed yet
			status, err := termuxStatusService(svBase, fakeExec, tc.svcName)
			if err != nil {
				t.Fatalf("status before install failed: %v", err)
			}
			if status != "not installed" {
				t.Fatalf("expected 'not installed', got %q", status)
			}

			// 2. Install creates run and log/run with 0700 perms
			if err := termuxInstallService(svBase, prefix, tc.svcName, tc.script); err != nil {
				t.Fatalf("install failed: %v", err)
			}

			runPath := filepath.Join(svBase, tc.svcName, "run")
			logRunPath := filepath.Join(svBase, tc.svcName, "log", "run")
			for _, p := range []string{runPath, logRunPath} {
				info, err := os.Stat(p)
				if err != nil {
					t.Fatalf("stat %s failed: %v", p, err)
				}
				if info.Mode().Perm() != 0o700 {
					t.Fatalf("expected mode 0700 on %s, got %o", p, info.Mode().Perm())
				}
			}
			// runit starts a new service folder within seconds, unless it holds "down"
			downPath := filepath.Join(svBase, tc.svcName, "down")
			if _, err := os.Stat(downPath); err != nil {
				t.Fatalf("install must not start the service: %v", err)
			}
			if err := termuxStartService(svBase, fakeExec, tc.svcName); err != nil {
				t.Fatalf("start failed: %v", err)
			}
			_ = os.Remove(recordFile) // the calls are checked from here on
			if err := termuxInstallService(svBase, prefix, tc.svcName, tc.script); err != nil {
				t.Fatalf("reinstall failed: %v", err)
			}
			if _, err := os.Stat(downPath); !os.IsNotExist(err) {
				t.Fatalf("no down file after start and reinstall, got: %v", err)
			}
			logRunBytes, err := os.ReadFile(logRunPath)
			if err != nil {
				t.Fatalf("read log/run failed: %v", err)
			}
			expectedLogDir := filepath.Join(prefix, "var", "log", "sv", tc.svcName)
			if !strings.Contains(string(logRunBytes), "svlogd -tt '"+expectedLogDir+"'") {
				t.Fatalf("unexpected log/run contents:\n%s", string(logRunBytes))
			}

			// 3. Status while stopped
			status, err = termuxStatusService(svBase, fakeExec, tc.svcName)
			if err != nil {
				t.Fatalf("status while stopped failed: %v", err)
			}
			if status != "installed/stopped" {
				t.Fatalf("expected 'installed/stopped', got %q", status)
			}

			// 4. Start
			if err := termuxStartService(svBase, fakeExec, tc.svcName); err != nil {
				t.Fatalf("start failed: %v", err)
			}

			// 5. Status while running
			svStatusOut = "run: " + tc.svcName + ": (pid 4321) 10s"
			status, err = termuxStatusService(svBase, fakeExec, tc.svcName)
			if err != nil {
				t.Fatalf("status while running failed: %v", err)
			}
			if status != "running" {
				t.Fatalf("expected 'running', got %q", status)
			}

			// 6. Stop
			svStatusOut = "down: " + tc.svcName + ": 0s"
			if err := termuxStopService(svBase, fakeExec, tc.svcName); err != nil {
				t.Fatalf("stop failed: %v", err)
			}

			// 7. Uninstall removes service directory
			if err := termuxUninstallService(svBase, fakeExec, tc.svcName); err != nil {
				t.Fatalf("uninstall failed: %v", err)
			}
			if _, err := os.Stat(filepath.Join(svBase, tc.svcName)); !os.IsNotExist(err) {
				t.Fatalf("expected service directory to be removed after uninstall")
			}

			status, err = termuxStatusService(svBase, fakeExec, tc.svcName)
			if err != nil {
				t.Fatalf("status after uninstall failed: %v", err)
			}
			if status != "not installed" {
				t.Fatalf("expected 'not installed' after uninstall, got %q", status)
			}

			// Verify sv command sequence
			callsBytes, err := os.ReadFile(recordFile)
			if err != nil {
				t.Fatalf("read record file: %v", err)
			}
			calls := strings.Split(strings.TrimSpace(string(callsBytes)), "\n")
			wantCalls := []string{
				"sv status " + tc.svcName,
				"sv up " + tc.svcName,
				"sv status " + tc.svcName,
				"sv -w 30 down " + tc.svcName,
				"sv status " + tc.svcName,
				"sv down " + tc.svcName,
			}
			if len(calls) != len(wantCalls) {
				t.Fatalf("expected %d sv calls (%v), got %d (%v)", len(wantCalls), wantCalls, len(calls), calls)
			}
			for i := range wantCalls {
				if calls[i] != wantCalls[i] {
					t.Fatalf("sv call %d: expected %q, got %q", i, wantCalls[i], calls[i])
				}
			}
		})
	}
}

func TestTermuxStatus_ErrorVsUnsupervised(t *testing.T) {
	tmpRoot := t.TempDir()
	svBase := filepath.Join(tmpRoot, "sv")
	const svcName = TermuxWebServiceName
	if err := termuxInstallService(svBase, "", svcName, "#!/bin/sh\n"); err != nil {
		t.Fatal(err)
	}

	// Missing supervise/ok is treated as installed/stopped.
	for _, msg := range []string{
		`warning: actr-web: unable to open supervise/ok: file does not exist`,
		`warning: actr-web: unable to open supervise/ok: no such file or directory`,
	} {
		unsupervisedExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
			return exec.CommandContext(ctx, "sh", "-c", fmt.Sprintf(`echo %q; exit 1`, msg))
		}
		status, err := termuxStatusService(svBase, unsupervisedExec, svcName)
		if err != nil {
			t.Fatalf("expected nil error for missing supervise/ok (%q), got: %v", msg, err)
		}
		if status != "installed/stopped" {
			t.Fatalf("expected installed/stopped, got %q", status)
		}
	}

	// Permission denied on supervise/ok MUST propagate as error.
	permDeniedExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "warning: demo: unable to open supervise/ok: permission denied"; exit 1`)
	}
	if _, err := termuxStatusService(svBase, permDeniedExec, svcName); err == nil {
		t.Fatal("expected error on supervise/ok permission denied")
	}

	// Combined missing supervise/ok with fatal diagnostic MUST propagate as error.
	combinedFatalExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `printf 'warning: actr-runner: unable to open supervise/ok: file does not exist\nfatal: permission denied\n'; exit 1`)
	}
	if _, err := termuxStatusService(svBase, combinedFatalExec, svcName); err == nil {
		t.Fatal("expected error when missing supervise/ok is combined with fatal diagnostic")
	}

	// Contradictory exit codes (e.g. exit 2, 127, or signal -1) MUST propagate error even with missing supervise/ok text.
	for _, script := range []string{
		`echo "warning: actr-web: unable to open supervise/ok: file does not exist"; exit 2`,
		`echo "warning: actr-web: unable to open supervise/ok: no such file or directory"; exit 127`,
		`echo "warning: actr-web: unable to open supervise/ok: file does not exist"; kill -KILL $$`,
	} {
		contradictoryExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
			return exec.CommandContext(ctx, "sh", "-c", script)
		}
		if status, err := termuxStatusService(svBase, contradictoryExec, svcName); err == nil {
			t.Fatalf("expected error for contradictory exit in %q, got status=%q", script, status)
		}
	}

	// Unexpected sv failure propagates error.
	failingExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "fail: permission denied"; exit 1`)
	}
	if _, err := termuxStatusService(svBase, failingExec, svcName); err == nil {
		t.Fatal("expected error on failing sv status")
	}

	// Non-zero exit with down: output propagates error.
	downExitOneExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "down: actr-web: 0s"; exit 1`)
	}
	if _, err := termuxStatusService(svBase, downExitOneExec, svcName); err == nil {
		t.Fatal("expected error when sv status exits non-zero with down: output")
	}

	// Unexpected exit 0 output propagates error.
	bogusExitZeroExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "unexpected"; exit 0`)
	}
	if _, err := termuxStatusService(svBase, bogusExitZeroExec, svcName); err == nil {
		t.Fatal("expected error on unexpected exit 0 sv status output")
	}

	// Timeout with partial "down: ..." output returns error (not installed/stopped).
	origTimeout := termuxSVTimeout
	termuxSVTimeout = 40 * time.Millisecond
	defer func() { termuxSVTimeout = origTimeout }()
	partialTimeoutExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "down: actr-web: 0s"; sleep 2`)
	}
	if _, err := termuxStatusService(svBase, partialTimeoutExec, svcName); err == nil {
		t.Fatal("expected timeout error when sv status exceeds deadline")
	}

	// Missing sv binary propagates error.
	missingBinExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "/nonexistent/sv-binary")
	}
	if _, err := termuxStatusService(svBase, missingBinExec, svcName); err == nil {
		t.Fatal("expected error on missing sv binary")
	}
}

func TestTermuxUninstall_FailurePreservesDirAndIdempotent(t *testing.T) {
	tmpRoot := t.TempDir()
	svBase := filepath.Join(tmpRoot, "sv")
	const svcName = TermuxWebServiceName
	if err := termuxInstallService(svBase, "", svcName, "#!/bin/sh\n"); err != nil {
		t.Fatal(err)
	}
	svcDir := filepath.Join(svBase, svcName)

	// 1. Genuine sv down failure (e.g. timeout) must NOT delete service directory.
	timeoutExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "timeout: down: actr-web: 10s"; exit 1`)
	}
	if err := termuxUninstallService(svBase, timeoutExec, svcName); err == nil {
		t.Fatal("expected error when sv down fails")
	}
	if _, err := os.Stat(filepath.Join(svcDir, "run")); err != nil {
		t.Fatalf("expected run script to be preserved on sv down failure: %v", err)
	}

	// 1b. Permission denied on supervise/ok must NOT delete service directory.
	permDeniedExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "warning: demo: unable to open supervise/ok: permission denied"; exit 1`)
	}
	if err := termuxUninstallService(svBase, permDeniedExec, svcName); err == nil {
		t.Fatal("expected error when sv down reports supervise/ok permission denied")
	}
	if _, err := os.Stat(filepath.Join(svcDir, "run")); err != nil {
		t.Fatalf("expected run script to be preserved on permission denied: %v", err)
	}

	// 1b2. Combined missing supervise/ok with fatal diagnostic must NOT delete service directory.
	combinedFatalExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `printf 'warning: actr-runner: unable to open supervise/ok: file does not exist\nfatal: permission denied\n'; exit 1`)
	}
	if err := termuxUninstallService(svBase, combinedFatalExec, svcName); err == nil {
		t.Fatal("expected error when sv down reports missing supervise/ok combined with fatal diagnostic")
	}
	if _, err := os.Stat(filepath.Join(svcDir, "run")); err != nil {
		t.Fatalf("expected run script to be preserved on combined fatal diagnostic: %v", err)
	}

	// 1c. Context deadline exceeded with partial output must NOT delete service directory.
	origTimeout := termuxSVTimeout
	termuxSVTimeout = 40 * time.Millisecond
	partialTimeoutExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "down: actr-web: 0s"; sleep 2`)
	}
	err := termuxUninstallService(svBase, partialTimeoutExec, svcName)
	termuxSVTimeout = origTimeout
	if err == nil {
		t.Fatal("expected error when sv down times out")
	}
	if _, err := os.Stat(filepath.Join(svcDir, "run")); err != nil {
		t.Fatalf("expected run script to be preserved on timeout: %v", err)
	}

	// 1d. Non-ErrNotExist stat error on run script must fail and preserve service directory.
	if os.Geteuid() != 0 {
		if err := os.Chmod(svcDir, 0o000); err != nil {
			t.Fatal(err)
		}
		err = termuxUninstallService(svBase, func(ctx context.Context, name string, args ...string) *exec.Cmd {
			t.Fatal("sv should not be called when stat(run) fails")
			return nil
		}, svcName)
		_ = os.Chmod(svcDir, 0o700)
		if err == nil {
			t.Fatal("expected error when stat(run) returns permission denied")
		}
		if _, statErr := os.Stat(filepath.Join(svcDir, "run")); statErr != nil {
			t.Fatalf("expected run script to be preserved after stat error: %v", statErr)
		}
	}

	// 1e. Contradictory exit codes (e.g. exit 2, 127, or signal -1) must NOT delete service directory.
	for _, script := range []string{
		`echo "warning: actr-web: unable to open supervise/ok: file does not exist"; exit 2`,
		`echo "warning: actr-web: unable to open supervise/ok: no such file or directory"; exit 127`,
		`echo "warning: actr-web: unable to open supervise/ok: file does not exist"; kill -KILL $$`,
	} {
		contradictoryExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
			return exec.CommandContext(ctx, "sh", "-c", script)
		}
		if err := termuxUninstallService(svBase, contradictoryExec, svcName); err == nil {
			t.Fatalf("expected error for contradictory exit in %q", script)
		}
		if _, err := os.Stat(filepath.Join(svcDir, "run")); err != nil {
			t.Fatalf("expected run script to be preserved for %q: %v", script, err)
		}
	}

	// 2. Missing supervise/ok is treated as ok and removes service directory.
	unsupervisedExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "sh", "-c", `echo "warning: actr-web: unable to open supervise/ok: file does not exist"; exit 1`)
	}
	if err := termuxUninstallService(svBase, unsupervisedExec, svcName); err != nil {
		t.Fatalf("expected uninstall to succeed without supervise/ok: %v", err)
	}
	if _, err := os.Stat(svcDir); !os.IsNotExist(err) {
		t.Fatalf("expected service dir to be deleted, stat err=%v", err)
	}

	// 3. Repeated uninstall is idempotent without calling sv.
	neverExec := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		t.Fatal("sv should not be called when service dir does not exist")
		return nil
	}
	if err := termuxUninstallService(svBase, neverExec, svcName); err != nil {
		t.Fatalf("expected repeated uninstall to succeed, got: %v", err)
	}
}

func TestTermuxStop_GracefulWaitAndPolling(t *testing.T) {
	if defaultStopTimeout < 30*time.Second {
		t.Fatalf("expected defaultStopTimeout >= 30s, got %s", defaultStopTimeout)
	}

	tmpRoot := t.TempDir()
	svBase := filepath.Join(tmpRoot, "sv")
	const svcName = TermuxRunnerServiceName
	if err := termuxInstallService(svBase, "", svcName, "#!/bin/sh\n"); err != nil {
		t.Fatal(err)
	}

	origTimeout := defaultStopTimeout
	origPoll := stopPollInterval
	defer func() {
		defaultStopTimeout = origTimeout
		stopPollInterval = origPoll
	}()
	defaultStopTimeout = 500 * time.Millisecond
	stopPollInterval = 15 * time.Millisecond

	statusCalls := 0
	var gotDownArgs string
	execFn := func(ctx context.Context, name string, args ...string) *exec.Cmd {
		if len(args) >= 3 && args[0] == "-w" && args[2] == "down" {
			gotDownArgs = strings.Join(args, " ")
			return exec.CommandContext(ctx, "true")
		}
		if len(args) >= 2 && args[0] == "status" {
			statusCalls++
			if statusCalls < 3 {
				return exec.CommandContext(ctx, "echo", "run: "+svcName+": (pid 1234) 2s")
			}
			return exec.CommandContext(ctx, "echo", "down: "+svcName+": 0s")
		}
		return exec.CommandContext(ctx, "true")
	}

	if err := termuxStopService(svBase, execFn, svcName); err != nil {
		t.Fatalf("expected termuxStopService to poll until down, got: %v", err)
	}
	if gotDownArgs != "-w 1 down "+svcName {
		t.Fatalf("expected -w 1 down %s, got %q", svcName, gotDownArgs)
	}
	if statusCalls < 3 {
		t.Fatalf("expected at least 3 status polls, got %d", statusCalls)
	}
}

func TestTermuxInstallWritesRunLast(t *testing.T) {
	root := t.TempDir()
	prefix := filepath.Join(root, "file")
	if err := os.WriteFile(prefix, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := termuxInstallService(root, prefix, TermuxWebServiceName, "#!/bin/sh\n"); err == nil {
		t.Fatal("expected the log folder to fail")
	}
	if _, err := os.Stat(filepath.Join(root, TermuxWebServiceName, "down")); err != nil {
		t.Errorf("down must be written first: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, TermuxWebServiceName, "run")); !os.IsNotExist(err) {
		t.Errorf("run must be written last, got: %v", err)
	}
}

func TestTermuxStartWaitsForRunit(t *testing.T) {
	calls := 0
	execFn := func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		calls++
		if calls < 3 {
			return exec.CommandContext(ctx, "sh", "-c", "echo 'warning: actr-web: unable to open supervise/ok: file does not exist'; exit 1")
		}
		return exec.CommandContext(ctx, "true")
	}
	if err := termuxStartService(t.TempDir(), execFn, TermuxWebServiceName); err != nil {
		t.Fatalf("expected start to wait for runit, got: %v", err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 tries, got %d", calls)
	}
}

func TestTermuxWebLogPath(t *testing.T) {
	if got, want := termuxWebLogPath("/p", "/cfg"), filepath.Join("/p", "var", "log", "sv", "actr-web"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := termuxWebLogPath("", "/cfg"), filepath.Join("/cfg", "web.log"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
