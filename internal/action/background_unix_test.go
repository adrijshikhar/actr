//go:build unix

package action_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/action"
	"github.com/adrijshikhar/actr/internal/platform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecuteNodeAction_BackgroundProgramGoesOn(t *testing.T) {
	old := platform.BackgroundOutputWait
	platform.BackgroundOutputWait = 200 * time.Millisecond
	t.Cleanup(func() { platform.BackgroundOutputWait = old })

	dir := t.TempDir()
	read := func(name string) int {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
		return n
	}
	t.Cleanup(func() {
		if pid := read("pid"); pid > 1 {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
	script := filepath.Join(dir, "main.js") // run by sh, standing in for node
	require.NoError(t, os.WriteFile(script, []byte(
		"(i=0; while [ $i -lt 600 ]; do i=$((i+1)); echo tick; echo $i > "+dir+"/count; sleep 0.05; done) &\n"+
			"echo $! > "+dir+"/pid\necho ready\n"), 0o600))

	var out bytes.Buffer
	require.NoError(t, action.ExecuteNodeAction(context.Background(), "/bin/sh", script, nil, &out, &out))
	assert.Contains(t, out.String(), "ready")
	from := read("count")
	require.Eventually(t, func() bool { return read("count") >= from+5 }, 3*time.Second, 10*time.Millisecond,
		"the background program stopped")
}
