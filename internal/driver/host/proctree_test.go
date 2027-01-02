//go:build unix

package host

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/driver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHelperChild is not a test: it starts "sleep 60" in its own group, or holds 200 MB in its own group.
func TestHelperChild(t *testing.T) {
	switch os.Getenv("ACTR_TEST_HELPER") {
	case "group":
		cmd := exec.Command("sleep", "60")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		require.NoError(t, cmd.Start())
		writePID(t, cmd.Process.Pid)
		_ = cmd.Wait()
	case "memory":
		require.NoError(t, syscall.Setpgid(0, 0))
		writePID(t, os.Getpid())
		held := make([]byte, 200<<20)
		for i := 0; i < len(held); i += 4096 {
			held[i] = 1
		}
		time.Sleep(60 * time.Second)
		_ = held[0]
	default:
		t.Skip("helper process")
	}
}

func writePID(t *testing.T, pid int) {
	t.Helper()
	pidFile := os.Getenv("ACTR_TEST_PID_FILE")
	require.NoError(t, os.WriteFile(pidFile+".tmp", []byte(strconv.Itoa(pid)), 0o600))
	require.NoError(t, os.Rename(pidFile+".tmp", pidFile))
}

func TestHostDriver_CancelKillsChildInOwnGroup(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var childPID atomic.Int64
	t.Cleanup(func() {
		if pid := int(childPID.Load()); pid > 1 {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	go func() {
		defer cancel()
		for ctx.Err() == nil {
			if data, err := os.ReadFile(pidFile); err == nil {
				if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
					childPID.Store(int64(pid))
					return
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
	}()
	timeout := time.AfterFunc(30*time.Second, cancel)
	defer timeout.Stop()

	var out bytes.Buffer
	_, _ = NewDriver().ExecuteStep(ctx, &driver.StepSpec{
		ID:               "own-group",
		WorkingDirectory: t.TempDir(),
		Script:           `"` + os.Args[0] + `" -test.run='^TestHelperChild$'; true`,
		Environment:      map[string]string{"ACTR_TEST_HELPER": "group", "ACTR_TEST_PID_FILE": pidFile},
	}, &out, &out)

	pid := int(childPID.Load())
	require.Greater(t, pid, 1, "helper did not start: %s", out.String())
	assert.Eventually(t, func() bool { return syscall.Kill(pid, 0) == syscall.ESRCH },
		3*time.Second, 20*time.Millisecond, "sleep %d survived the cancel", pid)
}

func TestProcessWatchdog_ChildMemoryCountsAndKillsJob(t *testing.T) {
	cmd := exec.Command("sh", "-c", `"$0" -test.run='^TestHelperChild$'; true`, os.Args[0])
	pidFile := filepath.Join(t.TempDir(), "pid")
	cmd.Env = append(os.Environ(), "ACTR_TEST_HELPER=memory", "ACTR_TEST_PID_FILE="+pidFile)
	setProcessGroup(cmd)
	require.NoError(t, cmd.Start())
	t.Cleanup(func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })

	var exceeded atomic.Bool
	watchdog := newProcessWatchdog(cmd.Process.Pid, 100<<20, 20*time.Millisecond, func(int) { exceeded.Store(true) })
	watchdog.Start()
	defer watchdog.Stop()

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		assert.Error(t, err)
		assert.True(t, exceeded.Load())
	case <-time.After(30 * time.Second):
		t.Fatal("job over the memory limit was not killed")
	}

	data, err := os.ReadFile(pidFile)
	require.NoError(t, err)
	pid, err := strconv.Atoi(string(data))
	require.NoError(t, err)
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	assert.Eventually(t, func() bool { return syscall.Kill(pid, 0) == syscall.ESRCH },
		3*time.Second, 20*time.Millisecond, "child %d in its own group survived the memory limit", pid)
}
