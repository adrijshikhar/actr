//go:build unix

package host

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/driver"
	"github.com/adrijshikhar/actr/internal/platform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const hint = "A background program is still running. Its output is no longer logged."

func shortBackgroundWait(t *testing.T, d time.Duration) {
	t.Helper()
	old := platform.BackgroundOutputWait
	platform.BackgroundOutputWait = d
	t.Cleanup(func() { platform.BackgroundOutputWait = old })
}

// loopScript leaves a loop running that prints, and records its pid and a counter in dir.
func loopScript(t *testing.T, dir string) string {
	t.Helper()
	t.Cleanup(func() {
		if pid := readInt(filepath.Join(dir, "pid")); pid > 1 {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	return "(i=0; while [ $i -lt 600 ]; do i=$((i+1)); echo tick; echo $i > " + dir + "/count; sleep 0.05; done) &\n" +
		"echo $! > " + dir + "/pid\necho ready\n"
}

func readInt(path string) int {
	data, _ := os.ReadFile(path)
	n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
	return n
}

// requireStillPrinting waits until the loop has printed a few more times.
func requireStillPrinting(t *testing.T, dir string) {
	t.Helper()
	count := filepath.Join(dir, "count")
	from := readInt(count)
	require.Eventually(t, func() bool { return readInt(count) >= from+5 }, 3*time.Second, 10*time.Millisecond,
		"the background program stopped")
}

func runStep(ctx context.Context, d *Driver, dir, script string, out io.Writer) (*driver.StepResult, error) {
	return d.ExecuteStep(ctx, &driver.StepSpec{ID: "s", Script: script, WorkingDirectory: dir}, out, out)
}

func TestExecuteStep_BackgroundProgramGoesOn(t *testing.T) {
	shortBackgroundWait(t, 200*time.Millisecond)
	dir := t.TempDir()
	var out bytes.Buffer
	res, err := runStep(context.Background(), NewDriver(), dir, loopScript(t, dir), &out)
	require.NoError(t, err)
	assert.Equal(t, 0, res.ExitCode)
	assert.Contains(t, out.String(), "ready")
	assert.Contains(t, out.String(), hint)
	requireStillPrinting(t, dir)
}

func TestExecuteStep_BackgroundProgramKeepsExitCode(t *testing.T) {
	shortBackgroundWait(t, 200*time.Millisecond)
	dir := t.TempDir()
	res, err := runStep(context.Background(), NewDriver(), dir, loopScript(t, dir)+"exit 3\n", io.Discard)
	require.Error(t, err)
	assert.Equal(t, 3, res.ExitCode)
}

type lateWriter struct {
	returned atomic.Bool
	late     atomic.Int32
	buf      bytes.Buffer // unguarded: -race reports a write that overlaps the read below
}

func (w *lateWriter) Write(p []byte) (int, error) {
	if w.returned.Load() {
		w.late.Add(1)
	}
	return w.buf.Write(p)
}

func TestExecuteStep_NoWriteAfterReturn(t *testing.T) {
	shortBackgroundWait(t, 200*time.Millisecond)
	dir := t.TempDir()
	w := &lateWriter{}
	_, err := runStep(context.Background(), NewDriver(), dir, loopScript(t, dir), w)
	require.NoError(t, err)
	w.returned.Store(true)
	_ = w.buf.String()
	requireStillPrinting(t, dir)
	assert.Zero(t, w.late.Load())
}

func TestExecuteStep_ShortBackgroundProgramIsLogged(t *testing.T) {
	shortBackgroundWait(t, 5*time.Second)
	var out bytes.Buffer
	_, err := runStep(context.Background(), NewDriver(), t.TempDir(), "(echo one; sleep 0.1; echo two) &\necho ready\n", &out)
	require.NoError(t, err)
	assert.Contains(t, out.String(), "one")
	assert.Contains(t, out.String(), "two")
	assert.NotContains(t, out.String(), hint)
}

type countingLimiter struct{ cleanups atomic.Int32 }

func (l *countingLimiter) Apply(context.Context, int, *config.LimitsConfig) (func(), error) {
	return func() { l.cleanups.Add(1) }, nil
}
func (l *countingLimiter) IsOOMKilled(int) bool { return false }

// The cgroup clean-up kills every process in the group, so it must wait for the end of the job.
func TestExecuteStep_LimitsStayWhileBackgroundProgramRuns(t *testing.T) {
	shortBackgroundWait(t, 200*time.Millisecond)
	dir := t.TempDir()
	limiter := &countingLimiter{}
	d := NewDriver().WithLimiter(limiter)
	require.NoError(t, d.PrepareJob(context.Background(), &driver.JobContext{Limits: &config.LimitsConfig{Pids: 100}}))
	ctx, background := platform.WithBackground(context.Background())
	defer background.Close()

	_, err := runStep(ctx, d, dir, "true\n", io.Discard)
	require.NoError(t, err)
	assert.EqualValues(t, 1, limiter.cleanups.Load())

	_, err = runStep(ctx, d, dir, loopScript(t, dir), io.Discard)
	require.NoError(t, err)
	assert.EqualValues(t, 1, limiter.cleanups.Load())
	background.Close()
	assert.EqualValues(t, 2, limiter.cleanups.Load())
}
