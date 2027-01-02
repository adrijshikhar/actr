package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/vault"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebCmd_Help(t *testing.T) {
	buf := new(bytes.Buffer)
	errBuf := new(bytes.Buffer)
	root := newRootCmd(buf, errBuf)
	root.SetOut(buf)
	root.SetErr(errBuf)
	root.SetArgs([]string{"web", "--help"})

	err := root.Execute()
	require.NoError(t, err)

	out := buf.String()
	assert.Contains(t, out, "web dashboard")
	assert.Contains(t, out, "--port")
	assert.Contains(t, out, "--no-open")
	assert.Contains(t, out, "--demo")
	assert.Contains(t, out, "--config-dir")
	assert.Contains(t, out, "18490")
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

var webAddressPattern = regexp.MustCompile(`running at (http://\S+)`)

// startTestWeb runs "actr web" on a free port until stop is called or the test ends.
func startTestWeb(t *testing.T, args ...string) (base string, stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	out := &syncBuffer{}
	cmd := newWebCmd()
	cmd.SetOut(out)
	cmd.SetErr(out)
	cmd.SetArgs(append([]string{"--port", "0"}, args...))
	done := make(chan error, 1)
	go func() { done <- cmd.ExecuteContext(ctx) }()
	stop = sync.OnceFunc(func() {
		cancel()
		select {
		case err := <-done:
			assert.NoError(t, err)
		case <-time.After(5 * time.Second):
			t.Error("web did not shut down")
		}
	})
	t.Cleanup(stop)
	require.Eventually(t, func() bool {
		m := webAddressPattern.FindStringSubmatch(out.String())
		if m != nil {
			base = m[1]
		}
		return base != ""
	}, 5*time.Second, 10*time.Millisecond, "no address: %s", out)
	return base, stop
}

func TestWebRunsInTheTerminal(t *testing.T) {
	dir := t.TempDir()
	base, stop := startTestWeb(t, "--no-open", "--config-dir", dir)
	resp, err := http.Get(base + "/api/health")
	require.NoError(t, err)
	_ = resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.NoFileExists(t, filepath.Join(dir, "web.pid"))

	second := newWebCmd()
	second.SetOut(io.Discard)
	second.SetErr(io.Discard)
	second.SetArgs([]string{"--port", "19321", "--no-open", "--config-dir", dir})
	err = second.Execute()
	require.ErrorContains(t, err, "a dashboard already runs for "+dir+`. Stop it with Ctrl+C in its terminal, or with "actr web stop". For a second one use another --config-dir and --port`)
	stop()
}

func TestWebSaysWhenThePortIsTaken(t *testing.T) {
	var lc net.ListenConfig
	l, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	_, port, err := net.SplitHostPort(l.Addr().String())
	require.NoError(t, err)

	cmd := newWebCmd()
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	cmd.SetArgs([]string{"--port", port, "--no-open", "--config-dir", t.TempDir()})
	err = cmd.Execute()
	require.ErrorContains(t, err, "port "+port)
	require.ErrorContains(t, err, "--port")
}

func TestWebOptionsAndWebYAML(t *testing.T) {
	file := 19000
	cfg := config.WebYAMLConfig{Host: "0.0.0.0", Port: &file}
	resolve := func(args ...string) (int, string, error) {
		cmd := newWebCmd()
		require.NoError(t, cmd.Flags().Parse(args))
		port, _ := cmd.Flags().GetInt("port")
		host, _ := cmd.Flags().GetString("host")
		err := applyWebYAMLDefaults(cmd, cfg, &port, &host)
		return port, host, err
	}

	port, host, err := resolve()
	require.NoError(t, err)
	assert.Equal(t, 19000, port)
	assert.Equal(t, "0.0.0.0", host)

	port, host, err = resolve("--port", "20001", "--host", "127.0.0.2")
	require.NoError(t, err)
	assert.Equal(t, 20001, port)
	assert.Equal(t, "127.0.0.2", host)

	_, _, err = resolve("--port", "70000")
	require.ErrorContains(t, err, "invalid port 70000")

	assert.Equal(t, service.DefaultWebPort, effectivePort(0, true))
	assert.Equal(t, 0, effectivePort(0, false))
	assert.Equal(t, 19000, effectivePort(19000, true))
}

func TestWebServiceArgsAreOptionsOfWeb(t *testing.T) {
	args := service.WebCLIArgs("/tmp/actr")
	require.Equal(t, []string{"web", "--managed", "--config-dir", "/tmp/actr"}, args)
	require.NoError(t, newWebCmd().Flags().Parse(args[1:]))
}

func TestWebCmd_Adapters(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "history.db")
	store, err := history.NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	// Record a run in sqlite store
	runMeta := &monitor.RunMetadata{
		ID:        "run-web-adapter-1",
		Name:      "Adapter Run",
		Workflow:  "test.yml",
		Repo:      "test/repo",
		RepoAlias: "test",
		Status:    monitor.StatusSuccess,
		StartedAt: time.Now().Add(-10 * time.Minute),
		EndedAt:   time.Now(),
		MetricsSummary: monitor.RunMetricsSummary{
			PeakCPUPercent: 75,
			PeakRSSBytes:   256 * 1024 * 1024,
		},
		Steps: []*monitor.StepMetadata{
			{ID: "step-1", Name: "Step 1", Status: monitor.StatusSuccess},
		},
	}
	err = store.RecordRun(runMeta)
	require.NoError(t, err)
	err = store.AppendStepLogs("run-web-adapter-1", "step-1", []string{"log line 1", "log line 2"})
	require.NoError(t, err)

	adapter := &historyRunStoreAdapter{store: store}
	ctx := context.Background()

	// 1. GetRuns
	runs, total, err := adapter.GetRuns(ctx, 10, 0, "", "", "")
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, runs, 1)
	assert.Equal(t, "run-web-adapter-1", runs[0].ID)

	// Filter by repo
	runs, total, err = adapter.GetRuns(ctx, 10, 0, "other/repo", "", "")
	require.NoError(t, err)
	assert.Equal(t, 0, total)
	assert.Empty(t, runs)

	// Filter by status
	_, total, err = adapter.GetRuns(ctx, 10, 0, "", "failure", "")
	require.NoError(t, err)
	assert.Equal(t, 0, total)

	// Filter by query
	runs, total, err = adapter.GetRuns(ctx, 10, 0, "", "", "Adapter")
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, runs, 1)

	// 2. GetRun
	rec, err := adapter.GetRun(ctx, "run-web-adapter-1")
	require.NoError(t, err)
	assert.Equal(t, "run-web-adapter-1", rec.ID)

	// 3. GetRunSteps
	steps, err := adapter.GetRunSteps(ctx, "run-web-adapter-1")
	require.NoError(t, err)
	require.Len(t, steps, 1)
	assert.Equal(t, "step-1", steps[0].ID)

	// 4. GetStepLogs
	logs, err := adapter.GetStepLogs(ctx, "run-web-adapter-1", "step-1")
	require.NoError(t, err)
	assert.Equal(t, []string{"log line 1", "log line 2"}, logs)

	// Non-existent step logs
	nonLogs, err := adapter.GetStepLogs(ctx, "run-web-adapter-1", "non-existent")
	require.NoError(t, err)
	assert.Empty(t, nonLogs)

	// 5. GetRunMetrics
	metrics, err := adapter.GetRunMetrics(ctx, "run-web-adapter-1")
	require.NoError(t, err)
	assert.Empty(t, metrics)

	// 6. Service daemon controller
	ctrl := &serviceDaemonController{}
	status, err := ctrl.Status()
	// Service status may be not installed or stopped in test env
	assert.NoError(t, err)
	assert.NotEmpty(t, status)

	// 7. Vault Secret Manager Adapter with mock provider
	mockVault := vault.NewMockProvider(nil)
	vAdapter := &vaultSecretManagerAdapter{provider: mockVault}
	err = vAdapter.SetSecret(ctx, "TEST_KEY", "secret-val", "")
	require.NoError(t, err)
	list, err := vAdapter.ListSecrets(ctx)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "TEST_KEY", list[0].Key)
	err = vAdapter.DeleteSecret(ctx, "TEST_KEY")
	require.NoError(t, err)

	// 8. Monitor Client Adapter (EventSubscriber & MetricsProvider)
	mClient := monitor.NewClient(filepath.Join(tmpDir, "nonexistent.sock"))
	subAdapter := &monitorClientAdapter{client: mClient}
	evCh, cancelSub, err := subAdapter.SubscribeEvents(ctx)
	require.NoError(t, err)
	require.NotNil(t, evCh)
	require.NotNil(t, cancelSub)
	cancelSub()

	// Metrics query returns error on unreachable unix socket
	_, _ = subAdapter.GetCurrentMetrics(ctx)
}

func TestWebCmd_ResolveVaultForDir(t *testing.T) {
	tmpDir := t.TempDir()

	// 1. Empty dir returns default provider
	p, err := resolveVaultForDir(tmpDir)
	require.NoError(t, err)
	assert.NotNil(t, p)

	// 2. Dir with config.yaml specifying encrypted-file provider
	cfgContent := `
version: "1"
vault:
  providers:
    - type: encrypted-file
      path: secrets.enc
      auth:
        passphrase: "test-passphrase"
`
	err = os.WriteFile(filepath.Join(tmpDir, "config.yaml"), []byte(cfgContent), 0600)
	require.NoError(t, err)

	p, err = resolveVaultForDir(tmpDir)
	require.NoError(t, err)
	assert.NotNil(t, p)
}

func TestWebCmd_UnboundedStepLogsLookup(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "history.db")
	store, err := history.NewSQLiteStore(dbPath)
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	// Insert 60 runs. The oldest run (index 0) has the target step
	ctx := context.Background()
	for i := 0; i < 60; i++ {
		runID := fmt.Sprintf("run-unbounded-%02d", i)
		stepID := fmt.Sprintf("step-unbounded-%02d", i)
		runMeta := &monitor.RunMetadata{
			ID:        runID,
			Name:      fmt.Sprintf("Run %d", i),
			Workflow:  "ci.yml",
			Repo:      "test/repo",
			Status:    monitor.StatusSuccess,
			StartedAt: time.Now().Add(time.Duration(i) * time.Minute),
			EndedAt:   time.Now().Add(time.Duration(i)*time.Minute + 10*time.Second),
			Steps: []*monitor.StepMetadata{
				{ID: stepID, Name: fmt.Sprintf("Step %d", i), Status: monitor.StatusSuccess},
			},
		}
		err = store.RecordRun(runMeta)
		require.NoError(t, err)
		err = store.AppendStepLogs(runID, stepID, []string{fmt.Sprintf("log line for step %d", i)})
		require.NoError(t, err)
	}

	adapter := newHistoryRunStoreAdapter(store)

	// Step from oldest run (step-unbounded-00) must be retrievable even though there are 60 runs
	logs, err := adapter.GetStepLogs(ctx, "run-unbounded-00", "step-unbounded-00")
	require.NoError(t, err)
	assert.Equal(t, []string{"log line for step 0"}, logs)

	// Step from newest run (step-unbounded-59) must also be retrievable
	logsNewest, err := adapter.GetStepLogs(ctx, "run-unbounded-59", "step-unbounded-59")
	require.NoError(t, err)
	assert.Equal(t, []string{"log line for step 59"}, logsNewest)
}

func TestWebCmd_VaultAdapterRejectsNonGlobalScope(t *testing.T) {
	mockVault := vault.NewMockProvider(nil)
	vAdapter := &vaultSecretManagerAdapter{provider: mockVault}
	ctx := context.Background()

	err := vAdapter.SetSecret(ctx, "K", "v", "global")
	require.NoError(t, err)
	err = vAdapter.SetSecret(ctx, "K2", "v2", "")
	require.NoError(t, err)
	err = vAdapter.SetSecret(ctx, "K3", "v3", "repo:owner/name")
	require.Error(t, err)
	assert.ErrorIs(t, err, web.ErrUnsupportedSecretScope)

	list, err := vAdapter.ListSecrets(ctx)
	require.NoError(t, err)
	assert.Len(t, list, 2)
}

func TestWebCmd_HistoryAdapterCountRunsByStatus(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := history.NewSQLiteStore(filepath.Join(tmpDir, "history.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	require.NoError(t, store.RecordRun(&monitor.RunMetadata{
		ID: "r-q1", Name: "Q1", Repo: "test/repo", Status: monitor.StatusQueued, StartedAt: time.Now(),
	}))
	require.NoError(t, store.RecordRun(&monitor.RunMetadata{
		ID: "r-r1", Name: "R1", Repo: "test/repo", Status: monitor.StatusRunning, StartedAt: time.Now(),
	}))
	require.NoError(t, store.RecordRun(&monitor.RunMetadata{
		ID: "r-r2", Name: "R2", Repo: "test/repo", Status: monitor.StatusRunning, StartedAt: time.Now(),
	}))
	require.NoError(t, store.RecordRun(&monitor.RunMetadata{
		ID: "r-s1", Name: "S1", Repo: "test/repo", Status: monitor.StatusSuccess, StartedAt: time.Now(),
	}))

	adapter := newHistoryRunStoreAdapter(store)
	q, r, err := adapter.CountRunsByStatus(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, q)
	assert.Equal(t, 2, r)
}

func TestWebCmd_HistoryAdapterGetStepLogsTail(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := history.NewSQLiteStore(filepath.Join(tmpDir, "history.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	require.NoError(t, store.RecordRun(&monitor.RunMetadata{
		ID:        "run-tail-adapter",
		Name:      "Tail Test",
		Repo:      "test/repo",
		Status:    monitor.StatusSuccess,
		StartedAt: time.Now(),
		Steps: []*monitor.StepMetadata{
			{ID: "step-1", Name: "Step 1", Status: monitor.StatusSuccess},
		},
	}))
	require.NoError(t, store.AppendStepLogs("run-tail-adapter", "step-1", []string{"l1", "l2", "l3", "l4", "l5"}))

	adapter := newHistoryRunStoreAdapter(store)
	tail, err := adapter.GetStepLogsTail(context.Background(), "run-tail-adapter", "step-1", 3)
	require.NoError(t, err)
	assert.Equal(t, []string{"l3", "l4", "l5"}, tail)
}

func TestWebCmd_HistoryAdapterGetTelemetryHistoryAndStepLogsRange(t *testing.T) {
	ctx := context.Background()

	// Nil store returns empty telemetry slice without error
	nilAdapter := newHistoryRunStoreAdapter(nil)
	emptyNil, err := nilAdapter.GetTelemetryHistory(ctx, "run-1", 10)
	require.NoError(t, err)
	assert.Empty(t, emptyNil)

	tmpDir := t.TempDir()
	store, err := history.NewSQLiteStore(filepath.Join(tmpDir, "history.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	adapter := newHistoryRunStoreAdapter(store)

	// Empty SQLite store returns empty slice
	emptyRun, err := adapter.GetTelemetryHistory(ctx, "run-tel-1", 10)
	require.NoError(t, err)
	assert.Empty(t, emptyRun)
	emptyRecent, err := adapter.GetTelemetryHistory(ctx, "", 10)
	require.NoError(t, err)
	assert.Empty(t, emptyRecent)

	baseTime := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Second)
	require.NoError(t, store.RecordRun(&monitor.RunMetadata{
		ID:        "run-tel-1",
		Name:      "Telemetry Test",
		Repo:      "test/repo",
		Status:    monitor.StatusSuccess,
		StartedAt: baseTime,
		Steps: []*monitor.StepMetadata{
			{ID: "step-1", Name: "Step 1", Status: monitor.StatusSuccess},
		},
	}))
	require.NoError(t, store.RecordTelemetrySample("run-tel-1", "repo-a", &monitor.TelemetrySample{
		Timestamp: baseTime.Add(1 * time.Second),
		StepCPU:   10.0,
	}))
	require.NoError(t, store.RecordTelemetrySample("run-tel-1", "repo-a", &monitor.TelemetrySample{
		Timestamp: baseTime.Add(2 * time.Second),
		StepCPU:   20.0,
	}))
	require.NoError(t, store.RecordTelemetrySample("run-tel-1", "repo-a", &monitor.TelemetrySample{
		Timestamp: baseTime.Add(3 * time.Second),
		StepCPU:   30.0,
	}))
	require.NoError(t, store.RecordTelemetrySample("run-tel-2", "repo-b", &monitor.TelemetrySample{
		Timestamp: baseTime.Add(4 * time.Second),
		StepCPU:   40.0,
	}))

	// Populated run-specific telemetry (limit=2 returns latest 2 in chronological order)
	runSamples, err := adapter.GetTelemetryHistory(ctx, "run-tel-1", 2)
	require.NoError(t, err)
	require.Len(t, runSamples, 2)
	assert.Equal(t, 20.0, runSamples[0].StepCPU)
	assert.Equal(t, 30.0, runSamples[1].StepCPU)

	// Populated recent telemetry across all runs when runID is empty
	recentSamples, err := adapter.GetTelemetryHistory(ctx, "", 10)
	require.NoError(t, err)
	assert.Len(t, recentSamples, 4)

	// Step logs range pagination
	require.NoError(t, store.AppendStepLogs("run-tel-1", "step-1", []string{"l0", "l1", "l2", "l3", "l4"}))
	lines, total, err := adapter.GetStepLogsRange(ctx, "run-tel-1", "step-1", 1, 2)
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	assert.Equal(t, []string{"l1", "l2"}, lines)

	linesOutOfRange, total, err := adapter.GetStepLogsRange(ctx, "run-tel-1", "step-1", 5, 2)
	require.NoError(t, err)
	assert.Equal(t, 5, total)
	assert.Empty(t, linesOutOfRange)

	missingLines, missingTotal, err := adapter.GetStepLogsRange(ctx, "run-tel-1", "missing-step", 0, 5)
	require.NoError(t, err)
	assert.Equal(t, 0, missingTotal)
	assert.Empty(t, missingLines)
}

func TestWebCmd_InstallAndUninstallSubcommands(t *testing.T) {
	newWebInstallFake(t)

	tmpDir := t.TempDir()
	cfgContent := "version: \"1\"\n"
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "config.yaml"), []byte(cfgContent), 0o600))

	require.NoError(t, config.SaveWebConfig(tmpDir, config.WebYAMLConfig{Host: "0.0.0.0"}))

	var gotBin, gotCfgDir string
	webInstallFunc = func(binPath, configDir string) error {
		gotBin = binPath
		gotCfgDir = configDir
		return nil
	}
	uninstallCalled := false
	webUninstallFunc = func() error {
		uninstallCalled = true
		return nil
	}

	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{
		"web", "install",
		"--bin", "/usr/local/bin/actr",
		"--config-dir", tmpDir,
		"--port", "19999",
	}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Equal(t, "/usr/local/bin/actr", gotBin)
	assert.Equal(t, tmpDir, gotCfgDir)
	assert.Contains(t, stdout.String(), "Web service installed successfully")

	savedWeb, err := config.LoadWebYAMLConfig(tmpDir)
	require.NoError(t, err)
	assert.Equal(t, "0.0.0.0", savedWeb.Host)
	require.NotNil(t, savedWeb.Port)
	assert.Equal(t, 19999, *savedWeb.Port)

	gotConfigYAML, err := os.ReadFile(filepath.Join(tmpDir, "config.yaml"))
	require.NoError(t, err)
	assert.Equal(t, cfgContent, string(gotConfigYAML))

	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"web", "uninstall"}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.True(t, uninstallCalled)
	assert.Contains(t, stdout.String(), "Web service uninstalled successfully")
}

func TestWebCmd_HistoryAdapterSearchWorkflowCaseInsensitiveAndCancelled(t *testing.T) {
	tmpDir := t.TempDir()
	store, err := history.NewSQLiteStore(filepath.Join(tmpDir, "history.db"))
	require.NoError(t, err)
	defer func() { _ = store.Close() }()

	base := time.Now().UTC().Add(-10 * time.Minute)
	require.NoError(t, store.RecordRun(&monitor.RunMetadata{
		ID:        "run-wf-1",
		Name:      "linux-build",
		Workflow:  "Nightly Release Workflow",
		Repo:      "owner/actr",
		Status:    monitor.StatusCancelled,
		StartedAt: base,
	}))
	require.NoError(t, store.RecordRun(&monitor.RunMetadata{
		ID:        "run-wf-2",
		Name:      "macos-test",
		Workflow:  `CI_50%_Matrix build	est`,
		Repo:      "owner/actr",
		Status:    monitor.StatusFailed,
		StartedAt: base.Add(time.Minute),
	}))

	require.NoError(t, store.RecordRun(&monitor.RunMetadata{
		ID:        "run-wf-3",
		Name:      "search-decoy",
		Workflow:  "CIa50xMatrix buildtest",
		Repo:      "owner/actr",
		Status:    monitor.StatusSuccess,
		StartedAt: base.Add(2 * time.Minute),
	}))

	adapter := newHistoryRunStoreAdapter(store)
	ctx := context.Background()

	// Matches workflow case-insensitively
	runs, total, err := adapter.GetRuns(ctx, 25, 0, "", "", "nightly release")
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, runs, 1)
	assert.Equal(t, "run-wf-1", runs[0].ID)

	for _, query := range []string{"50%", "CI_", `build	est`} {
		runs, total, err = adapter.GetRuns(ctx, 25, 0, "", "", query)
		require.NoError(t, err)
		assert.Equal(t, 1, total, "query %q", query)
		require.Len(t, runs, 1)
		assert.Equal(t, "run-wf-2", runs[0].ID, "query %q", query)
	}

	// Filters by cancelled without matching failed
	runs, total, err = adapter.GetRuns(ctx, 25, 0, "", "cancelled", "")
	require.NoError(t, err)
	assert.Equal(t, 1, total)
	require.Len(t, runs, 1)
	assert.Equal(t, monitor.StatusCancelled, runs[0].Status)
}

func TestWebCmd_ResolveMaxConcurrentJobsAndMonitorUptime(t *testing.T) {
	// Multi-repo supervisor defaults to 2
	multiDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(multiDir, "config.yaml"), []byte("version: \"1\"\nrepos:\n  a:\n    url: https://github.com/o/a\n"), 0o600))
	assert.Equal(t, 2, web.ResolveMaxConcurrentJobs(multiDir))

	// Explicit multi-repo limit
	require.NoError(t, os.WriteFile(filepath.Join(multiDir, "config.yaml"), []byte("version: \"1\"\nglobal:\n  max_concurrent_jobs: 5\nrepos:\n  a:\n    url: https://github.com/o/a\n"), 0o600))
	assert.Equal(t, 5, web.ResolveMaxConcurrentJobs(multiDir))

	// Single runner defaults to 1
	singleDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(singleDir, ".runner"), []byte(`{"agentName":"r1"}`), 0o600))
	assert.Equal(t, 1, web.ResolveMaxConcurrentJobs(singleDir))

	assert.Equal(t, 8, demoMaxConcurrentJobs())

	// monitorClientAdapter implements web.UptimeProvider and returns daemon uptime from monitor.Server
	sockDir, err := os.MkdirTemp("", "actr-web-mon-*")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(sockDir) })
	sockPath := filepath.Join(sockDir, "mon.sock")
	monSrv := monitor.NewServer(sockPath, "test")
	require.NoError(t, monSrv.Start())
	defer func() { _ = monSrv.Stop() }()

	adapter := &monitorClientAdapter{client: monitor.NewClient(sockPath)}
	var upProv web.UptimeProvider = adapter
	time.Sleep(time.Second)
	up, err := upProv.GetUptime(context.Background())
	require.NoError(t, err)
	assert.GreaterOrEqual(t, up, int64(1))
}

func TestWebCmd_SettingsAskTheDaemonOfTheConfigFolder(t *testing.T) {
	dir, err := os.MkdirTemp("", "sock") // short: a unix socket path has a length limit
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Setenv("HOME", t.TempDir())
	var told atomic.Bool
	listener, err := net.Listen("unix", filepath.Join(dir, "daemon.sock"))
	require.NoError(t, err)
	daemon := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/retention" {
			told.Store(true)
			return
		}
		_ = json.NewEncoder(w).Encode(monitor.Snapshot{ActiveJobs: []*monitor.JobInfo{{ID: "j"}}})
	})}
	go func() { _ = daemon.Serve(listener) }()
	t.Cleanup(func() { _ = daemon.Close() })

	base, _ := startTestWeb(t, "--no-open", "--config-dir", dir)

	resp, err := http.Get(base + "/api/storage")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	var status web.StorageStatus
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&status))
	assert.Equal(t, 1, status.JobsRunning)

	req, err := http.NewRequest(http.MethodPut, base+"/api/storage/limits", strings.NewReader(`{"max_runs":5,"max_log_mb":10,"max_metric_days":1}`))
	require.NoError(t, err)
	saved, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	_ = saved.Body.Close()
	assert.True(t, told.Load())
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = l.Close() }()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

func TestWebRefusesExtraWords(t *testing.T) {
	var out, errOut bytes.Buffer
	root := newRootCmd(&out, &errOut)
	// a folder that is a file: without the check the command fails instead of serving
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	root.SetArgs([]string{"web", "stauts", "--config-dir", file})
	require.ErrorContains(t, root.Execute(), `unknown command "stauts" for "actr web"`)
}

func TestWebBrowser(t *testing.T) {
	origBrowser, origHeadless := openBrowserFunc, isHeadlessFunc
	t.Cleanup(func() { openBrowserFunc, isHeadlessFunc = origBrowser, origHeadless })
	opened := make(chan string, 1)
	openBrowserFunc = func(url string) error {
		opened <- url
		return nil
	}
	dir := t.TempDir()
	require.NoError(t, config.SaveWebConfig(dir, config.WebYAMLConfig{PublicURL: "https://a.example"}))

	isHeadlessFunc = func() bool { return false }
	_, stop := startTestWeb(t, "--config-dir", dir)
	select {
	case url := <-opened:
		assert.Equal(t, "https://a.example", url)
	case <-time.After(5 * time.Second):
		t.Fatal("no browser opened")
	}
	stop()

	for name, tc := range map[string]struct {
		headless bool
		args     []string
	}{
		"--no-open": {args: []string{"--no-open"}},
		// a managed service turns port 0 into the default port, which may be taken
		"--managed":  {args: []string{"--managed", "--port", freePort(t)}},
		"no display": {headless: true},
	} {
		isHeadlessFunc = func() bool { return tc.headless }
		_, stop := startTestWeb(t, append(tc.args, "--config-dir", dir)...)
		select {
		case <-opened:
			t.Errorf("%s: browser opened", name)
		case <-time.After(300 * time.Millisecond):
		}
		stop()
	}
}

func TestWebInstallPutsConfigBackWhenInstallFails(t *testing.T) {
	newWebInstallFake(t)
	webInstallFunc = func(string, string) error { return errors.New("boom") }

	dir := t.TempDir()
	path := filepath.Join(dir, "web.yaml")
	run := func() {
		cmd := newWebCmd()
		cmd.SetOut(new(bytes.Buffer))
		cmd.SetErr(new(bytes.Buffer))
		cmd.SetArgs([]string{"install", "--config-dir", dir, "--port", "19555"})
		require.ErrorContains(t, cmd.Execute(), "boom")
	}
	run()
	assert.NoFileExists(t, path)

	old := []byte("# mine\nname: box\n")
	require.NoError(t, os.WriteFile(path, old, 0o600))
	run()
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, old, got)
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}
