package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/history"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/vault"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWebCmd_Flags(t *testing.T) {
	cmd := newWebCmd()

	// Verify flag defaults
	portFlag := cmd.Flag("port")
	require.NotNil(t, portFlag, "port flag should exist")
	assert.Equal(t, "18490", portFlag.DefValue)
	assert.Equal(t, "p", portFlag.Shorthand)

	noOpenFlag := cmd.Flag("no-open")
	require.NotNil(t, noOpenFlag, "no-open flag should exist")
	assert.Equal(t, "false", noOpenFlag.DefValue)

	fgFlag := cmd.Flag("foreground")
	require.NotNil(t, fgFlag, "foreground flag should exist")
	assert.Equal(t, "false", fgFlag.DefValue)
	assert.Equal(t, "f", fgFlag.Shorthand)

	devFlag := cmd.Flag("dev")
	require.NotNil(t, devFlag, "dev flag should exist")
	assert.Equal(t, "false", devFlag.DefValue)

	cfgDirFlag := cmd.Flag("config-dir")
	require.NotNil(t, cfgDirFlag, "config-dir flag should exist")
	assert.Equal(t, config.DefaultConfigDir(), cfgDirFlag.DefValue)

	sockFlag := cmd.Flag("sock")
	require.NotNil(t, sockFlag, "sock flag should exist")
	assert.Equal(t, "", sockFlag.DefValue)

	demoFlag := cmd.Flag("demo")
	require.NotNil(t, demoFlag, "demo flag should exist")
	assert.Equal(t, "false", demoFlag.DefValue)

	// Check subcommands
	subCmds := make(map[string]bool)
	for _, c := range cmd.Commands() {
		subCmds[c.Name()] = true
	}
	assert.True(t, subCmds["start"], "expected start subcommand")
	assert.True(t, subCmds["status"], "expected status subcommand")
	assert.True(t, subCmds["stop"], "expected stop subcommand")
	assert.True(t, subCmds["install"], "expected install subcommand")
	assert.True(t, subCmds["uninstall"], "expected uninstall subcommand")
}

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
	assert.Contains(t, out, "--dev")
	assert.Contains(t, out, "--no-open")
	assert.Contains(t, out, "--foreground")
	assert.Contains(t, out, "--demo")
	assert.Contains(t, out, "--config-dir")
	assert.Contains(t, out, "--sock")
	assert.Contains(t, out, "18490")
}

func TestWebCmd_DefaultPortEnv(t *testing.T) {
	// Without env var
	t.Setenv("ACTR_WEB_PORT", "")
	assert.Equal(t, service.DefaultWebPort, resolveDefaultPort())

	// With valid env var
	t.Setenv("ACTR_WEB_PORT", "19999")
	assert.Equal(t, 19999, resolveDefaultPort())

	// With invalid env var
	t.Setenv("ACTR_WEB_PORT", "not-a-number")
	assert.Equal(t, service.DefaultWebPort, resolveDefaultPort())

	// With out-of-range env var
	t.Setenv("ACTR_WEB_PORT", "999999")
	assert.Equal(t, service.DefaultWebPort, resolveDefaultPort())
}

func TestWebCmd_PIDLifecycle(t *testing.T) {
	tmpDir := t.TempDir()

	// 1. Read non-existent PID file
	info, err := readWebPID(tmpDir)
	assert.Nil(t, info)
	assert.True(t, os.IsNotExist(err))

	// 2. Write valid PID file
	err = writeWebPID(tmpDir, 4242, 18490)
	require.NoError(t, err)

	pidPath := filepath.Join(tmpDir, "web.pid")
	assert.FileExists(t, pidPath)

	// 3. Read back PID file
	info, err = readWebPID(tmpDir)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.Equal(t, 4242, info.PID)
	assert.Equal(t, 18490, info.Port)
	assert.False(t, info.StartedAt.IsZero())

	// 4. Remove own web PID when PID does not match current process
	err = removeOwnWebPID(tmpDir)
	require.NoError(t, err)
	assert.FileExists(t, pidPath, "PID should not be removed when PID does not match os.Getpid()")

	// 5. Remove own web PID when PID matches current process
	err = writeWebPID(tmpDir, os.Getpid(), 18490)
	require.NoError(t, err)
	err = removeOwnWebPID(tmpDir)
	require.NoError(t, err)
	assert.NoFileExists(t, pidPath, "PID should be removed when matching os.Getpid()")

	// 6. Direct removeWebPID
	err = writeWebPID(tmpDir, 1234, 18490)
	require.NoError(t, err)
	err = removeWebPID(tmpDir)
	require.NoError(t, err)
	assert.NoFileExists(t, pidPath)

	// 7. Removing already removed PID should not return error
	err = removeWebPID(tmpDir)
	assert.NoError(t, err)

	// 8. Corrupted PID file
	err = os.WriteFile(pidPath, []byte("invalid-json"), 0600)
	require.NoError(t, err)
	info, err = readWebPID(tmpDir)
	assert.Error(t, err)
	assert.Nil(t, info)
}

func TestWebCmd_HealthCheck(t *testing.T) {
	// Server responding with 200 OK
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/health" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
			return
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()

	_, portStr, err := net.SplitHostPort(ts.Listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)

	assert.True(t, checkServerHealth(port))

	// Server responding with 500 error
	tsErr := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer tsErr.Close()

	_, portStrErr, err := net.SplitHostPort(tsErr.Listener.Addr().String())
	require.NoError(t, err)
	portErr, err := strconv.Atoi(portStrErr)
	require.NoError(t, err)

	assert.False(t, checkServerHealth(portErr))

	// Port with nothing listening
	assert.False(t, checkServerHealth(1))
}

func TestWebCmd_StatusAndStop(t *testing.T) {
	tmpDir := t.TempDir()

	// 1. Status when stopped
	buf := new(bytes.Buffer)
	cmdStatus := newWebStatusCmd()
	cmdStatus.SetOut(buf)
	cmdStatus.SetArgs([]string{"--config-dir", tmpDir})

	err := cmdStatus.Execute()
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "actr web dashboard is stopped")

	// 2. Stop when stopped
	buf.Reset()
	cmdStop := newWebStopCmd()
	cmdStop.SetOut(buf)
	cmdStop.SetArgs([]string{"--config-dir", tmpDir})

	err = cmdStop.Execute()
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "not running")

	// 3. Stale PID file (dead process PID)
	err = writeWebPID(tmpDir, 9999999, 18490)
	require.NoError(t, err)

	buf.Reset()
	cmdStatus = newWebStatusCmd()
	cmdStatus.SetOut(buf)
	cmdStatus.SetArgs([]string{"--config-dir", tmpDir})
	err = cmdStatus.Execute()
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "actr web dashboard is stopped")
	// Stale PID file should be removed
	assert.NoFileExists(t, filepath.Join(tmpDir, "web.pid"))

	// 4. Fake dead PID file and stop
	err = writeWebPID(tmpDir, 9999999, 18490)
	require.NoError(t, err)

	buf.Reset()
	cmdStop = newWebStopCmd()
	cmdStop.SetOut(buf)
	cmdStop.SetArgs([]string{"--config-dir", tmpDir})
	err = cmdStop.Execute()
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "not running")
	assert.NoFileExists(t, filepath.Join(tmpDir, "web.pid"))
}

func TestWebCmd_ExecutionForeground(t *testing.T) {
	tmpDir := t.TempDir()

	cmd := newWebCmd()

	// Mock browser open to avoid opening browser during test
	origBrowser := openBrowserFunc
	browserOpened := false
	openBrowserFunc = func(url string) error {
		browserOpened = true
		return nil
	}
	defer func() {
		openBrowserFunc = origBrowser
	}()

	ctx, cancel := context.WithCancel(context.Background())
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"--foreground", "--port", "0", "--no-open", "--config-dir", tmpDir})

	done := make(chan error, 1)
	go func() {
		done <- cmd.ExecuteContext(ctx)
	}()

	// Wait for PID file to be written
	pidPath := filepath.Join(tmpDir, "web.pid")
	var pidErr error
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			t.Fatalf("webCmd exited prematurely: %v (output: %s)", err, buf.String())
		default:
		}
		if _, pidErr = os.Stat(pidPath); pidErr == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	require.NoError(t, pidErr, "PID file should be written in foreground mode")

	info, err := readWebPID(tmpDir)
	require.NoError(t, err)
	require.NotNil(t, info)
	assert.Equal(t, os.Getpid(), info.PID)
	assert.Greater(t, info.Port, 0)

	// Verify server health endpoint is responding
	assert.True(t, checkServerHealth(info.Port))

	// Stop the foreground server
	cancel()

	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("webCmd did not shut down within timeout")
	}

	assert.False(t, browserOpened, "browser should not have been opened with --no-open")

	// PID file should be removed on shutdown
	assert.NoFileExists(t, pidPath)
}

func TestWebCmd_StartSubcommand(t *testing.T) {
	tmpDir := t.TempDir()

	cmd := newWebStartCmd()

	ctx, cancel := context.WithCancel(context.Background())
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"--foreground", "--port", "0", "--no-open", "--config-dir", tmpDir})

	done := make(chan error, 1)
	go func() {
		done <- cmd.ExecuteContext(ctx)
	}()

	pidPath := filepath.Join(tmpDir, "web.pid")
	var pidErr error
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			t.Fatalf("webStartCmd exited prematurely: %v", err)
		default:
		}
		if _, pidErr = os.Stat(pidPath); pidErr == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	require.NoError(t, pidErr)

	cancel()
	select {
	case err := <-done:
		assert.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("webStartCmd did not shut down within timeout")
	}
}

func TestWebCmd_Foreground_AlreadyRunning(t *testing.T) {
	tmpDir := t.TempDir()

	// Write PID of current process (alive)
	err := writeWebPID(tmpDir, os.Getpid(), 18490)
	require.NoError(t, err)

	cmd := newWebCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"--foreground", "--port", "0", "--config-dir", tmpDir})

	err = cmd.Execute()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "already running")
}

func TestWebCmd_Background_AlreadyRunning(t *testing.T) {
	tmpDir := t.TempDir()

	// Mock server running at a test port
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"version":"v0.2.0"}`))
	}))
	defer ts.Close()

	_, portStr, err := net.SplitHostPort(ts.Listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)

	// Write PID of current process (alive) pointing to this test server
	err = writeWebPID(tmpDir, os.Getpid(), port)
	require.NoError(t, err)

	cmd := newWebCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"--config-dir", tmpDir, "--no-open"})

	err = cmd.Execute()
	require.NoError(t, err)
	assert.Contains(t, buf.String(), "already running")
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

func TestWebCmd_Status_LiveUnresponsiveDoesNotRemovePID(t *testing.T) {
	tmpDir := t.TempDir()

	// Write PID of current process (alive) on a closed/unresponsive port
	err := writeWebPID(tmpDir, os.Getpid(), 1)
	require.NoError(t, err)

	cmdStatus := newWebStatusCmd()
	buf := new(bytes.Buffer)
	cmdStatus.SetOut(buf)
	cmdStatus.SetArgs([]string{"--config-dir", tmpDir})

	err = cmdStatus.Execute()
	require.NoError(t, err)

	out := buf.String()
	assert.Contains(t, out, "unresponsive")
	// PID file MUST NOT be removed!
	assert.FileExists(t, filepath.Join(tmpDir, "web.pid"))
}

func TestWebCmd_Background_LiveUnresponsiveReturnsErrorWithoutRemovingPID(t *testing.T) {
	tmpDir := t.TempDir()

	// Write PID of current process (alive) on a closed/unresponsive port
	err := writeWebPID(tmpDir, os.Getpid(), 1)
	require.NoError(t, err)

	cmd := newWebCmd()
	buf := new(bytes.Buffer)
	cmd.SetOut(buf)
	cmd.SetArgs([]string{"--config-dir", tmpDir, "--no-open"})

	err = cmd.Execute()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "unresponsive")
	// PID file MUST NOT be removed!
	assert.FileExists(t, filepath.Join(tmpDir, "web.pid"))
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

func TestWebCmd_SecureCookieFlagAndEnv(t *testing.T) {
	t.Setenv("ACTR_WEB_SECURE_COOKIE", "")
	assert.False(t, resolveDefaultSecureCookie())
	t.Setenv("ACTR_WEB_SECURE_COOKIE", "true")
	assert.True(t, resolveDefaultSecureCookie())

	cmd := newWebCmd()
	flag := cmd.Flag("secure-cookie")
	require.NotNil(t, flag)
	assert.Equal(t, "true", flag.DefValue)

	startCmd := newWebStartCmd()
	startFlag := startCmd.Flag("secure-cookie")
	require.NotNil(t, startFlag)
	assert.Equal(t, "true", startFlag.DefValue)
}

func TestWebCmd_StatusRespectsRecordedHost(t *testing.T) {
	tmpDir := t.TempDir()
	err := writeWebPIDWithHost(tmpDir, os.Getpid(), 1, "10.0.0.5")
	require.NoError(t, err)

	cmdStatus := newWebStatusCmd()
	buf := new(bytes.Buffer)
	cmdStatus.SetOut(buf)
	cmdStatus.SetArgs([]string{"--config-dir", tmpDir})
	require.NoError(t, cmdStatus.Execute())
	assert.Contains(t, buf.String(), "http://10.0.0.5:1")

	// Explicit --host overrides recorded host
	buf.Reset()
	cmdStatus = newWebStatusCmd()
	cmdStatus.SetOut(buf)
	cmdStatus.SetArgs([]string{"--config-dir", tmpDir, "--host", "10.0.0.9"})
	require.NoError(t, cmdStatus.Execute())
	assert.Contains(t, buf.String(), "http://10.0.0.9:1")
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

func TestWebCmd_ConfigYAMLPrecedence(t *testing.T) {
	tmpDir := t.TempDir()
	cfgContent := `
version: "1"
global:
  web:
    host: "0.0.0.0"
    port: 19490
    secure_cookie: true
    no_open: true
    auth_token: "yaml-secret-token"
`
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "config.yaml"), []byte(cfgContent), 0o600))

	t.Setenv("ACTR_WEB_PORT", "19111")
	t.Setenv("ACTR_WEB_HOST", "10.0.0.2")
	t.Setenv("ACTR_WEB_TOKEN", "env-token")
	t.Setenv("ACTR_WEB_SECURE_COOKIE", "false")
	t.Setenv("ACTR_WEB_NO_OPEN", "false")

	// 1. config.yaml overrides ACTR_WEB_* env and defaults
	cmd := newWebCmd()
	require.NoError(t, cmd.Flags().Parse([]string{"--config-dir", tmpDir}))
	port, err := cmd.Flags().GetInt("port")
	require.NoError(t, err)
	host, err := cmd.Flags().GetString("host")
	require.NoError(t, err)
	token, err := cmd.Flags().GetString("auth-token")
	require.NoError(t, err)
	secure, err := cmd.Flags().GetBool("secure-cookie")
	require.NoError(t, err)
	noOpen, err := cmd.Flags().GetBool("no-open")
	require.NoError(t, err)

	require.NoError(t, applyWebYAMLDefaults(cmd, tmpDir, &port, &host, &token, &secure, &noOpen))
	assert.Equal(t, 19490, port)
	assert.Equal(t, "0.0.0.0", host)
	assert.Equal(t, "yaml-secret-token", token)
	assert.True(t, secure)
	assert.True(t, noOpen)

	// 2. Explicit CLI flags override config.yaml
	cmdOverride := newWebCmd()
	require.NoError(t, cmdOverride.Flags().Parse([]string{
		"--config-dir", tmpDir,
		"--port", "20001",
		"--host", "127.0.0.2",
		"--auth-token", "cli-token",
		"--secure-cookie=false",
		"--no-open=false",
	}))
	port, _ = cmdOverride.Flags().GetInt("port")
	host, _ = cmdOverride.Flags().GetString("host")
	token, _ = cmdOverride.Flags().GetString("auth-token")
	secure, _ = cmdOverride.Flags().GetBool("secure-cookie")
	noOpen, _ = cmdOverride.Flags().GetBool("no-open")

	require.NoError(t, applyWebYAMLDefaults(cmdOverride, tmpDir, &port, &host, &token, &secure, &noOpen))
	assert.Equal(t, 20001, port)
	assert.Equal(t, "127.0.0.2", host)
	assert.Equal(t, "cli-token", token)
	assert.False(t, secure)
	assert.False(t, noOpen)
}

func TestWebCmd_InstallAndUninstallSubcommands(t *testing.T) {
	origInstall := webInstallFunc
	origUninstall := webUninstallFunc
	t.Cleanup(func() {
		webInstallFunc = origInstall
		webUninstallFunc = origUninstall
	})

	tmpDir := t.TempDir()
	cfgContent := `
version: "1"
global:
  web:
    host: "0.0.0.0"
    port: 18500
    secure_cookie: true
    no_open: true
`
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "config.yaml"), []byte(cfgContent), 0o600))

	var gotBin, gotCfgDir string
	var gotNoOpen bool
	webInstallFunc = func(binPath, configDir string, noOpen bool) error {
		gotBin = binPath
		gotCfgDir = configDir
		gotNoOpen = noOpen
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
	assert.True(t, gotNoOpen)
	assert.Contains(t, stdout.String(), "Web service installed successfully")

	savedWeb, err := config.LoadWebYAMLConfig(tmpDir)
	require.NoError(t, err)
	assert.Equal(t, "0.0.0.0", savedWeb.Host)
	require.NotNil(t, savedWeb.Port)
	assert.Equal(t, 19999, *savedWeb.Port)
	require.NotNil(t, savedWeb.SecureCookie)
	assert.True(t, *savedWeb.SecureCookie)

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

func TestWebCmd_ServiceStatusAndStopFallback(t *testing.T) {
	origStatus := webStatusFunc
	origStop := webStopFunc
	origHeadless := isHeadlessFunc
	origTerminal := isTerminalFunc
	t.Cleanup(func() {
		webStatusFunc = origStatus
		webStopFunc = origStop
		isHeadlessFunc = origHeadless
		isTerminalFunc = origTerminal
	})

	tmpDir := t.TempDir()
	t.Setenv("ACTR_CONFIG_DIR", tmpDir)
	webStatusFunc = func() (string, error) { return "running", nil }
	stopCalled := false
	webStopFunc = func() error {
		stopCalled = true
		return nil
	}
	isHeadlessFunc = func() bool { return true }
	isTerminalFunc = func(uintptr) bool { return true }

	buf := new(bytes.Buffer)
	errBuf := new(bytes.Buffer)
	cmdStatus := newWebStatusCmd()
	cmdStatus.SetOut(buf)
	cmdStatus.SetErr(errBuf)
	require.NoError(t, cmdStatus.Execute())
	assert.Contains(t, buf.String(), "actr web dashboard service is running")
	assert.NotContains(t, buf.String(), "Headless host detected")
	assert.Contains(t, errBuf.String(), "Headless host detected")

	buf.Reset()
	errBuf.Reset()
	cmdStop := newWebStopCmd()
	cmdStop.SetOut(buf)
	cmdStop.SetErr(errBuf)
	require.NoError(t, cmdStop.Execute())
	assert.True(t, stopCalled)
	assert.Contains(t, buf.String(), "actr web dashboard service stopped")
}

func TestWebCmd_ExplicitConfigDirSkipsManagedService(t *testing.T) {
	origStatus := webStatusFunc
	origStop := webStopFunc
	origHeadless := isHeadlessFunc
	t.Cleanup(func() {
		webStatusFunc = origStatus
		webStopFunc = origStop
		isHeadlessFunc = origHeadless
	})

	otherDir := t.TempDir()
	isHeadlessFunc = func() bool { return false }
	statusCalled := false
	webStatusFunc = func() (string, error) {
		statusCalled = true
		return "running", nil
	}
	stopCalled := false
	webStopFunc = func() error {
		stopCalled = true
		return nil
	}

	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"web", "status", "--config-dir", otherDir}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.False(t, statusCalled, "explicit --config-dir must not consult global OS service status")
	assert.Contains(t, stdout.String(), "actr web dashboard is stopped")
	assert.NotContains(t, stdout.String(), "service is running")

	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"web", "stop", "--config-dir", otherDir}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.False(t, statusCalled, "explicit --config-dir must not consult global OS service status on stop")
	assert.False(t, stopCalled, "explicit --config-dir must not stop unrelated global OS service")
	assert.Contains(t, stdout.String(), "actr web dashboard is not running")
}

func TestWebCmd_YAMLBoolAndPortPrecedence(t *testing.T) {
	cases := []struct {
		name           string
		yaml           string
		envSecure      string
		envNoOpen      string
		cliArgs        []string
		wantSecure     bool
		wantNoOpen     bool
		wantPort       int
		wantErrContain string
	}{
		{
			name:       "omitted YAML bools preserve env true",
			yaml:       "version: '1'\nglobal:\n  web:\n    port: 19001\n",
			envSecure:  "true",
			envNoOpen:  "true",
			wantSecure: true,
			wantNoOpen: true,
			wantPort:   19001,
		},
		{
			name:       "YAML false overrides env true",
			yaml:       "version: '1'\nglobal:\n  web:\n    secure_cookie: false\n    no_open: false\n",
			envSecure:  "true",
			envNoOpen:  "true",
			wantSecure: false,
			wantNoOpen: false,
			wantPort:   service.DefaultWebPort,
		},
		{
			name:       "YAML true overrides env false",
			yaml:       "version: '1'\nglobal:\n  web:\n    secure_cookie: true\n    no_open: true\n",
			envSecure:  "false",
			envNoOpen:  "false",
			wantSecure: true,
			wantNoOpen: true,
			wantPort:   service.DefaultWebPort,
		},
		{
			name:       "CLI flags override YAML true/false",
			yaml:       "version: '1'\nglobal:\n  web:\n    port: 19002\n    secure_cookie: true\n    no_open: false\n",
			envSecure:  "true",
			envNoOpen:  "false",
			cliArgs:    []string{"--port", "18490", "--secure-cookie=false", "--no-open=true"},
			wantSecure: false,
			wantNoOpen: true,
			wantPort:   18490,
		},
		{
			name:       "CLI --port overrides invalid YAML port",
			yaml:       "version: '1'\nglobal:\n  web:\n    port: 70000\n",
			cliArgs:    []string{"--port", "18490"},
			wantSecure: false,
			wantNoOpen: false,
			wantPort:   18490,
		},
		{
			name:           "invalid YAML port fails when --port not passed",
			yaml:           "version: '1'\nglobal:\n  web:\n    port: 70000\n",
			wantErrContain: "invalid port 70000",
		},
		{
			name:           "malformed YAML returns error",
			yaml:           "{broken: [",
			wantErrContain: "config.yaml",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "config.yaml"), []byte(tc.yaml), 0o600))
			t.Setenv("ACTR_WEB_PORT", "")
			t.Setenv("ACTR_WEB_SECURE_COOKIE", tc.envSecure)
			t.Setenv("ACTR_WEB_NO_OPEN", tc.envNoOpen)

			cmd := newWebCmd()
			args := append([]string{"--config-dir", tmpDir}, tc.cliArgs...)
			require.NoError(t, cmd.Flags().Parse(args))

			port, err := cmd.Flags().GetInt("port")
			require.NoError(t, err)
			host, err := cmd.Flags().GetString("host")
			require.NoError(t, err)
			token, err := cmd.Flags().GetString("auth-token")
			require.NoError(t, err)
			secure, err := cmd.Flags().GetBool("secure-cookie")
			require.NoError(t, err)
			noOpen, err := cmd.Flags().GetBool("no-open")
			require.NoError(t, err)

			err = applyWebYAMLDefaults(cmd, tmpDir, &port, &host, &token, &secure, &noOpen)
			if tc.wantErrContain != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErrContain)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantPort, port)
			assert.Equal(t, tc.wantSecure, secure)
			assert.Equal(t, tc.wantNoOpen, noOpen)
		})
	}
}

func TestWebCmd_ServiceWebCLIArgsRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	require.NoError(t, config.SaveWebConfig(tmpDir, config.WebYAMLConfig{
		Host:         "0.0.0.0",
		Port:         func() *int { p := 19000; return &p }(),
		SecureCookie: func() *bool { b := true; return &b }(),
		NoOpen:       func() *bool { b := true; return &b }(),
	}))

	cliArgs := service.WebCLIArgs(tmpDir, false)
	require.NotEmpty(t, cliArgs)
	require.Equal(t, "web", cliArgs[0])
	assert.Contains(t, cliArgs, "--managed")
	assert.NotContains(t, cliArgs, "--host")
	assert.NotContains(t, cliArgs, "--port")

	cmd := newWebCmd()
	require.NoError(t, cmd.Flags().Parse(cliArgs[1:]))

	port, _ := cmd.Flags().GetInt("port")
	host, _ := cmd.Flags().GetString("host")
	token, _ := cmd.Flags().GetString("auth-token")
	secure, _ := cmd.Flags().GetBool("secure-cookie")
	noOpen, _ := cmd.Flags().GetBool("no-open")
	managed, _ := cmd.Flags().GetBool("managed")
	assert.True(t, managed)

	require.NoError(t, applyWebYAMLDefaults(cmd, tmpDir, &port, &host, &token, &secure, &noOpen))
	assert.Equal(t, 19000, port)
	assert.Equal(t, "0.0.0.0", host)
	assert.True(t, secure)
	assert.False(t, noOpen, "explicit --no-open=false from service args must override web.yaml true")

	// Old service argument lists with --host, --port, and --secure-cookie=false still override web.yaml.
	legacyArgs := []string{"--foreground", "--managed", "--host", "127.0.0.1", "--port", "19002", "--secure-cookie=false", "--no-open=false", "--config-dir", tmpDir}
	legacyCmd := newWebCmd()
	require.NoError(t, legacyCmd.Flags().Parse(legacyArgs))
	port, _ = legacyCmd.Flags().GetInt("port")
	host, _ = legacyCmd.Flags().GetString("host")
	token, _ = legacyCmd.Flags().GetString("auth-token")
	secure, _ = legacyCmd.Flags().GetBool("secure-cookie")
	noOpen, _ = legacyCmd.Flags().GetBool("no-open")
	require.NoError(t, applyWebYAMLDefaults(legacyCmd, tmpDir, &port, &host, &token, &secure, &noOpen))
	assert.Equal(t, "127.0.0.1", host)
	assert.Equal(t, 19002, port)
	assert.False(t, secure)
	assert.False(t, noOpen)

	bgArgs := buildBackgroundWebArgs(webStartOptions{
		port:         18490,
		host:         "127.0.0.1",
		secureCookie: false,
		publicURL:    "https://a.example",
		allowHTTP:    true,
		cfgDir:       tmpDir,
	})
	assert.Contains(t, bgArgs, "--no-open")
	assert.Contains(t, bgArgs, "--secure-cookie=false")
	assert.Contains(t, bgArgs, "--public-url")
	assert.Contains(t, bgArgs, "https://a.example")
	assert.Contains(t, bgArgs, "--allow-http=true")
}

func TestWebCmd_ManagedPortZeroUsesDefault(t *testing.T) {
	tmpDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, config.WebConfigFile), []byte("port: 0\n"), 0o600))

	cmd := newWebCmd()
	require.NoError(t, cmd.Flags().Parse([]string{"--managed", "--foreground", "--config-dir", tmpDir}))
	port, err := cmd.Flags().GetInt("port")
	require.NoError(t, err)
	managed, err := cmd.Flags().GetBool("managed")
	require.NoError(t, err)
	require.NoError(t, applyWebYAMLDefaults(cmd, tmpDir, &port, nil, nil, nil, nil))
	assert.Equal(t, 0, port)
	assert.Equal(t, service.DefaultWebPort, effectivePort(port, managed))
	assert.Equal(t, 0, effectivePort(0, false))
	assert.Equal(t, 19000, effectivePort(19000, true))
}

func TestWebCmd_PublicURLAndAllowHTTPDefaults(t *testing.T) {
	tmpDir := t.TempDir()
	require.NoError(t, config.SaveWebConfig(tmpDir, config.WebYAMLConfig{
		PublicURL: "https://a.example",
		AllowHTTP: true,
	}))

	cmd := newWebCmd()
	require.NoError(t, cmd.Flags().Parse([]string{"--config-dir", tmpDir}))
	pub, err := cmd.Flags().GetString("public-url")
	require.NoError(t, err)
	allow, err := cmd.Flags().GetBool("allow-http")
	require.NoError(t, err)
	require.NoError(t, applyPublicDefaults(cmd, tmpDir, &pub, &allow))
	assert.Equal(t, "https://a.example", pub)
	assert.True(t, allow)

	cmdOverride := newWebCmd()
	require.NoError(t, cmdOverride.Flags().Parse([]string{"--config-dir", tmpDir, "--public-url", "https://b.example", "--allow-http=false"}))
	pub, _ = cmdOverride.Flags().GetString("public-url")
	allow, _ = cmdOverride.Flags().GetBool("allow-http")
	require.NoError(t, applyPublicDefaults(cmdOverride, tmpDir, &pub, &allow))
	assert.Equal(t, "https://b.example", pub)
	assert.False(t, allow)

	startCmd := newWebStartCmd()
	require.NotNil(t, startCmd.Flag("public-url"))
	require.NotNil(t, startCmd.Flag("allow-http"))
}

func TestWebCmd_StatusHeadlessTipTTYOnly(t *testing.T) {
	origStatus := webStatusFunc
	origHeadless := isHeadlessFunc
	origTerminal := isTerminalFunc
	t.Cleanup(func() {
		webStatusFunc = origStatus
		isHeadlessFunc = origHeadless
		isTerminalFunc = origTerminal
	})

	tmpDir := t.TempDir()
	webStatusFunc = func() (string, error) { return "not installed", nil }
	isHeadlessFunc = func() bool { return true }

	// Non-TTY: neither stdout nor stderr receives the tip.
	isTerminalFunc = func(uintptr) bool { return false }
	var stdout, stderr bytes.Buffer
	cmdStatus := newWebStatusCmd()
	cmdStatus.SetOut(&stdout)
	cmdStatus.SetErr(&stderr)
	cmdStatus.SetArgs([]string{"--config-dir", tmpDir})
	require.NoError(t, cmdStatus.Execute())
	assert.NotContains(t, stdout.String(), "Headless host detected")
	assert.NotContains(t, stderr.String(), "Headless host detected")

	// TTY: tip goes to stderr only; stdout remains clean.
	isTerminalFunc = func(uintptr) bool { return true }
	stdout.Reset()
	stderr.Reset()
	cmdStatus = newWebStatusCmd()
	cmdStatus.SetOut(&stdout)
	cmdStatus.SetErr(&stderr)
	cmdStatus.SetArgs([]string{"--config-dir", tmpDir})
	require.NoError(t, cmdStatus.Execute())
	assert.NotContains(t, stdout.String(), "Headless host detected")
	assert.Contains(t, stderr.String(), "Headless host detected")
}

func TestWebCmd_StopManagedServiceBeforePIDWithLivePID(t *testing.T) {
	origStatus := webStatusFunc
	origStop := webStopFunc
	t.Cleanup(func() {
		webStatusFunc = origStatus
		webStopFunc = origStop
	})

	tmpDir := t.TempDir()
	t.Setenv("ACTR_CONFIG_DIR", tmpDir)

	child := exec.Command("sleep", "30")
	require.NoError(t, child.Start())
	t.Cleanup(func() {
		if child.Process != nil {
			_ = child.Process.Kill()
			_ = child.Wait()
		}
	})

	require.NoError(t, writeWebPID(tmpDir, child.Process.Pid, 18490))

	webStatusFunc = func() (string, error) { return "running", nil }
	stopCalls := 0
	webStopFunc = func() error {
		stopCalls++
		if stopCalls == 1 {
			return fmt.Errorf("mock service stop failure")
		}
		return nil
	}

	// If stopping the OS service fails, error is returned without deleting web.pid or killing the child PID.
	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"web", "stop"}, &stdout, &stderr)
	require.Equal(t, 1, code)
	assert.Equal(t, 1, stopCalls)
	assert.Contains(t, stderr.String(), "mock service stop failure")
	assert.FileExists(t, filepath.Join(tmpDir, "web.pid"))
	assert.True(t, isProcessAlive(child.Process.Pid), "child should still be alive when service stop fails")

	// When stopping the OS service succeeds, webStopFunc runs without calling terminateProcess on the child PID.
	stdout.Reset()
	stderr.Reset()
	code = dispatchWithContext(context.Background(), []string{"web", "stop"}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.Equal(t, 2, stopCalls)
	assert.Contains(t, stdout.String(), "actr web dashboard service stopped")
	assert.NoFileExists(t, filepath.Join(tmpDir, "web.pid"))
	assert.True(t, isProcessAlive(child.Process.Pid), "managed service path should run instead of directly killing PID")
}

func TestWebCmd_StartManagedServiceIgnoresStalePID(t *testing.T) {
	origStatus := webStatusFunc
	origStart := webStartFunc
	t.Cleanup(func() {
		webStatusFunc = origStatus
		webStartFunc = origStart
	})

	tmpDir := t.TempDir()
	t.Setenv("ACTR_CONFIG_DIR", tmpDir)

	const deadPID = 9999999
	require.False(t, isProcessAlive(deadPID))
	require.NoError(t, writeWebPID(tmpDir, deadPID, 18490))

	webStatusFunc = func() (string, error) { return "installed/stopped", nil }
	startCalled := false
	webStartFunc = func() error {
		startCalled = true
		return nil
	}

	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"web", "start"}, &stdout, &stderr)
	require.Equal(t, 0, code, "stderr: %s", stderr.String())
	assert.True(t, startCalled, "webStartFunc should be called when web.pid is stale")
	assert.Contains(t, stdout.String(), "actr web dashboard service started")
	assert.NoFileExists(t, filepath.Join(tmpDir, "web.pid"))
}

func TestWebCmd_StatusStartStopPropagateManagerErrorsAndFallbackOnUnsupportedOS(t *testing.T) {
	origStatus := webStatusFunc
	origStartBg := startWebBackgroundFunc
	origHeadless := isHeadlessFunc
	t.Cleanup(func() {
		webStatusFunc = origStatus
		startWebBackgroundFunc = origStartBg
		isHeadlessFunc = origHeadless
	})

	isHeadlessFunc = func() bool { return false }

	t.Run("manager unavailable propagates error on status, start, and stop", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Setenv("ACTR_CONFIG_DIR", tmpDir)
		webStatusFunc = func() (string, error) { return "", errors.New("manager unavailable") }
		bgCalled := false
		startWebBackgroundFunc = func(cmd *cobra.Command, opts webStartOptions) error {
			bgCalled = true
			return nil
		}

		for _, sub := range []string{"status", "start", "stop"} {
			var stdout, stderr bytes.Buffer
			code := dispatchWithContext(context.Background(), []string{"web", sub}, &stdout, &stderr)
			assert.NotEqual(t, 0, code, "web %s should fail on manager error", sub)
			assert.Contains(t, stderr.String(), "manager unavailable")
		}
		assert.False(t, bgCalled, "background startup must not run when service manager errors")
	})

	t.Run("ErrUnsupportedOS falls back to standalone mode on status, start, and stop", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Setenv("ACTR_CONFIG_DIR", tmpDir)
		webStatusFunc = func() (string, error) { return "", service.ErrUnsupportedOS }
		bgCalled := false
		startWebBackgroundFunc = func(cmd *cobra.Command, opts webStartOptions) error {
			bgCalled = true
			return nil
		}

		var stdout, stderr bytes.Buffer
		code := dispatchWithContext(context.Background(), []string{"web", "status"}, &stdout, &stderr)
		require.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Contains(t, stdout.String(), "actr web dashboard is stopped")

		stdout.Reset()
		stderr.Reset()
		code = dispatchWithContext(context.Background(), []string{"web", "stop"}, &stdout, &stderr)
		require.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.Contains(t, stdout.String(), "actr web dashboard is not running")

		stdout.Reset()
		stderr.Reset()
		code = dispatchWithContext(context.Background(), []string{"web", "start"}, &stdout, &stderr)
		require.Equal(t, 0, code, "stderr: %s", stderr.String())
		assert.True(t, bgCalled, "web start should fall back to standalone background startup on ErrUnsupportedOS")
	})
}

func TestWebCmd_ExplicitConfigDirRefusesManagedPIDStop(t *testing.T) {
	tmpDir := t.TempDir()

	child := exec.Command("sleep", "30")
	require.NoError(t, child.Start())
	t.Cleanup(func() {
		if child.Process != nil {
			_ = child.Process.Kill()
			_ = child.Wait()
		}
	})

	require.NoError(t, writeWebPIDInfo(tmpDir, webPIDInfo{
		PID:       child.Process.Pid,
		Port:      18490,
		Host:      "127.0.0.1",
		Managed:   true,
		StartedAt: time.Now().UTC(),
	}))

	var stdout, stderr bytes.Buffer
	code := dispatchWithContext(context.Background(), []string{"web", "stop", "--config-dir", tmpDir}, &stdout, &stderr)
	require.NotEqual(t, 0, code)
	assert.Contains(t, stderr.String(), "managed by the OS service")
	assert.Contains(t, stderr.String(), "without --config-dir")
	assert.FileExists(t, filepath.Join(tmpDir, "web.pid"))
	assert.True(t, isProcessAlive(child.Process.Pid), "managed child process must remain untouched")
}

func TestWebCmd_YAMLPortZeroPrecedence(t *testing.T) {
	cases := []struct {
		name     string
		yaml     string
		envPort  string
		cliArgs  []string
		wantPort int
	}{
		{
			name:     "YAML port 0 overrides ACTR_WEB_PORT env",
			yaml:     "version: '1'\nglobal:\n  web:\n    port: 0\n",
			envPort:  "9999",
			wantPort: 0,
		},
		{
			name:     "YAML port 0 without env",
			yaml:     "version: '1'\nglobal:\n  web:\n    port: 0\n",
			envPort:  "",
			wantPort: 0,
		},
		{
			name:     "CLI --port 18490 overrides invalid YAML port 70000",
			yaml:     "version: '1'\nglobal:\n  web:\n    port: 70000\n",
			cliArgs:  []string{"--port", "18490"},
			wantPort: 18490,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "config.yaml"), []byte(tc.yaml), 0o600))
			t.Setenv("ACTR_WEB_PORT", tc.envPort)

			cmd := newWebCmd()
			args := append([]string{"--config-dir", tmpDir}, tc.cliArgs...)
			require.NoError(t, cmd.Flags().Parse(args))
			port, err := cmd.Flags().GetInt("port")
			require.NoError(t, err)
			host, _ := cmd.Flags().GetString("host")
			token, _ := cmd.Flags().GetString("auth-token")
			secure, _ := cmd.Flags().GetBool("secure-cookie")
			noOpen, _ := cmd.Flags().GetBool("no-open")

			require.NoError(t, applyWebYAMLDefaults(cmd, tmpDir, &port, &host, &token, &secure, &noOpen))
			assert.Equal(t, tc.wantPort, port)
		})
	}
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

	ctx, cancel := context.WithCancel(context.Background())
	cmd := newWebCmd()
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetArgs([]string{"--foreground", "--port", "0", "--no-open", "--config-dir", dir, "--sock", filepath.Join(dir, "other.sock")})
	done := make(chan error, 1)
	go func() { done <- cmd.ExecuteContext(ctx) }()
	defer func() {
		cancel()
		assert.NoError(t, <-done)
	}()
	var info *webPIDInfo
	require.Eventually(t, func() bool {
		got, err := readWebPID(dir)
		if err != nil || got.Port <= 0 || !checkServerHealth(got.Port) {
			return false
		}
		info = got
		return true
	}, 5*time.Second, 20*time.Millisecond)
	base := fmt.Sprintf("http://127.0.0.1:%d", info.Port)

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

func TestWebBrowserOpensPublicURL(t *testing.T) {
	origBrowser := openBrowserFunc
	defer func() { openBrowserFunc = origBrowser }()
	opened := make(chan string, 1)
	openBrowserFunc = func(url string) error {
		opened <- url
		return nil
	}

	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	addr := srv.Listener.Addr().(*net.TCPAddr)
	dir := t.TempDir()
	require.NoError(t, writeWebPID(dir, os.Getpid(), addr.Port))
	cmd := newWebCmd()
	cmd.SetOut(new(bytes.Buffer))
	require.NoError(t, startWebBackground(cmd, webStartOptions{cfgDir: dir, host: "127.0.0.1", publicURL: "https://a.example"}))
	assert.Equal(t, "https://a.example", <-opened, "already running")

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd = newWebCmd()
	cmd.SetOut(new(bytes.Buffer))
	cmd.SetArgs([]string{"--foreground", "--port", "0", "--no-open=false", "--public-url", "https://a.example", "--config-dir", t.TempDir()})
	done := make(chan error, 1)
	go func() { done <- cmd.ExecuteContext(ctx) }()
	select {
	case url := <-opened:
		assert.Equal(t, "https://a.example", url, "foreground")
	case err := <-done:
		t.Fatalf("web exited early: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("no browser opened")
	}
	cancel()
	require.NoError(t, <-done)
}

func TestWebInstallPutsConfigBackWhenInstallFails(t *testing.T) {
	origInstall := webInstallFunc
	defer func() { webInstallFunc = origInstall }()
	webInstallFunc = func(string, string, bool) error { return errors.New("boom") }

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
