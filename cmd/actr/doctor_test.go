package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestDoctorCommand(t *testing.T) {
	var stdout, stderr bytes.Buffer
	ctx := context.Background()

	code := dispatchWithContext(ctx, []string{"doctor"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 from doctor, got %d. stderr: %s", code, stderr.String())
	}

	out := stdout.String()
	if !strings.Contains(out, "OS & Architecture") {
		t.Errorf("expected OS & Architecture in doctor output, got: %s", out)
	}
	if !strings.Contains(out, "Git") {
		t.Errorf("expected Git in doctor output, got: %s", out)
	}
}

func TestDoctorCommand_HeadlessTip(t *testing.T) {
	origHeadless := isHeadlessFunc
	origTerminal := isTerminalFunc
	t.Cleanup(func() {
		isHeadlessFunc = origHeadless
		isTerminalFunc = origTerminal
	})

	// Non-TTY stdout must never receive the headless tip on stdout or stderr.
	isHeadlessFunc = func() bool { return true }
	isTerminalFunc = func(uintptr) bool { return false }
	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"doctor"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 from doctor, got %d. stderr: %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "Headless host detected") {
		t.Errorf("did not expect headless tip on non-TTY stdout, got: %s", stdout.String())
	}
	if strings.Contains(stderr.String(), "Headless host detected") {
		t.Errorf("did not expect headless tip on non-TTY stderr, got: %s", stderr.String())
	}

	// Interactive TTY receives the headless tip on stderr only, keeping stdout clean.
	isTerminalFunc = func(uintptr) bool { return true }
	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"doctor"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 from doctor, got %d. stderr: %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), "Headless host detected") {
		t.Errorf("did not expect headless tip on stdout, got: %s", stdout.String())
	}
	if !strings.Contains(stderr.String(), `"actr web install --host 0.0.0.0", or with --public-url for an HTTPS address`) {
		t.Errorf("expected headless web tip on interactive stderr, got: %s", stderr.String())
	}

	// Non-headless TTY receives no headless tip.
	isHeadlessFunc = func() bool { return false }
	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"doctor"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 from doctor, got %d", code)
	}
	if strings.Contains(stdout.String(), "Headless host detected") || strings.Contains(stderr.String(), "Headless host detected") {
		t.Errorf("did not expect headless tip on non-headless host, stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
}
