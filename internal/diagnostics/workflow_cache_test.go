package diagnostics_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/diagnostics"
)

func writeSetupGoWorkflow(t *testing.T, root, uses, with string) {
	t.Helper()
	dir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir workflows: %v", err)
	}
	wf := fmt.Sprintf("jobs:\n  test:\n    runs-on: [self-hosted]\n    steps:\n      - uses: %s\n%s", uses, with)
	if err := os.WriteFile(filepath.Join(dir, "ci.yml"), []byte(wf), 0o644); err != nil {
		t.Fatalf("write workflow: %v", err)
	}
}

func warns(results []diagnostics.CheckResult) bool {
	return len(results) > 0 && results[0].Warning
}

func TestSetupGoCacheDefaultByVersion(t *testing.T) {
	cases := []struct {
		uses, with string
		want       bool
	}{
		{"actions/setup-go@v5", "", true},
		{"actions/setup-go@v4", "        with:\n          go-version: '1.24'\n", true},
		{"actions/setup-go@v3", "", false},
		{"actions/setup-go@v3.5.0", "", false},
		{"actions/setup-go@v2", "", false},
		{"actions/setup-go@v1", "", false},
		{"actions/setup-go@v10", "", true},
		{"actions/setup-go@0a12ed9d6a96ab950c8f026ed9f722fe0da7ef32", "", true},
		{"actions/setup-go@main", "", true},
		{"actions/setup-go@v3", "        with:\n          cache: true\n", true},
		{"actions/setup-go@v5", "        with:\n          cache: false\n", false},
		{"actions/setup-go@v5", "        with:\n          cache: 'false'\n", false},
	}
	for _, tc := range cases {
		t.Run(tc.uses+tc.with, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			cfgDir := t.TempDir()
			writeSetupGoWorkflow(t, cfgDir, tc.uses, tc.with)
			results := diagnostics.CheckRegisteredWorkflowCaches(cfgDir)
			if got := warns(results); got != tc.want {
				t.Fatalf("warning = %v, want %v: %+v", got, tc.want, results)
			}
		})
	}
}

func TestWorkflowCachesReadOnlyNewestJobFolder(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	cfgDir := t.TempDir()
	work := filepath.Join(cfgDir, "_work")
	old := filepath.Join(work, "test-11111111")
	repaired := filepath.Join(work, "test-22222222")
	writeSetupGoWorkflow(t, old, "actions/setup-go@v5", "")
	writeSetupGoWorkflow(t, repaired, "actions/setup-go@v5", "        with:\n          cache: false\n")
	// Newest of all, but without workflows: a job without checkout.
	bare := filepath.Join(work, "test-33333333")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	now := time.Now()
	for dir, age := range map[string]time.Duration{old: 2 * time.Hour, repaired: time.Hour, bare: 0} {
		if err := os.Chtimes(dir, now.Add(-age), now.Add(-age)); err != nil {
			t.Fatalf("chtimes: %v", err)
		}
	}

	results := diagnostics.CheckRegisteredWorkflowCaches(cfgDir)
	if warns(results) || len(results) != 1 || !strings.Contains(results[0].Message, "checked 1 workflow file(s)") {
		t.Fatalf("want one OK result for the newest workflows only, got %+v", results)
	}

	// The folder of the repository itself is still read.
	writeSetupGoWorkflow(t, cfgDir, "actions/setup-go@v5", "")
	if results := diagnostics.CheckRegisteredWorkflowCaches(cfgDir); !warns(results) {
		t.Fatalf("want a warning from the repository folder, got %+v", results)
	}
}

func TestWorkflowCachesReadAFileWithAnExpressionMatrix(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	cfgDir := t.TempDir()
	dir := filepath.Join(cfgDir, ".github", "workflows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	workflow := `jobs:
  fan:
    runs-on: ubuntu-latest
    strategy:
      matrix: ${{ fromJSON(needs.plan.outputs.matrix) }}
    steps: []
  build:
    runs-on: self-hosted
    steps:
      - uses: actions/setup-go@v5
`
	if err := os.WriteFile(filepath.Join(dir, "ci.yml"), []byte(workflow), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	if results := diagnostics.CheckRegisteredWorkflowCaches(cfgDir); !warns(results) {
		t.Fatalf("want a warning for the setup-go job, got %+v", results)
	}
}
