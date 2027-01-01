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
	t.Cleanup(func() { isHeadlessFunc = origHeadless })

	isHeadlessFunc = func() bool { return true }
	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"doctor"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 from doctor, got %d. stderr: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "actr web --host 0.0.0.0 --no-open") {
		t.Errorf("expected headless web tip in doctor output, got: %s", stdout.String())
	}

	isHeadlessFunc = func() bool { return false }
	stdout.Reset()
	code = dispatchWithContext(context.Background(), []string{"doctor"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("expected exit code 0 from doctor, got %d", code)
	}
	if strings.Contains(stdout.String(), "Headless host detected") {
		t.Errorf("did not expect headless tip on non-headless host, got: %s", stdout.String())
	}
}
