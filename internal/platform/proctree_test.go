//go:build unix

package platform

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHelperProcessTree is not a test: it starts the next level of a process tree and prints its pid.
func TestHelperProcessTree(t *testing.T) {
	level, err := strconv.Atoi(os.Getenv("ACTR_TEST_HELPER"))
	if err != nil {
		t.Skip("helper process")
	}
	var next *exec.Cmd
	if level > 1 {
		next = helperTree(level - 1)
	} else {
		next = exec.Command("sleep", "60")
		next.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
	next.Stdout = nil
	if level > 1 {
		next.Stdout = os.Stdout
	}
	require.NoError(t, next.Start())
	fmt.Printf("pid %d\n", next.Process.Pid)
	_ = next.Wait()
}

func helperTree(level int) *exec.Cmd {
	cmd := exec.Command(os.Args[0], "-test.run=^TestHelperProcessTree$")
	cmd.Env = append(os.Environ(), "ACTR_TEST_HELPER="+strconv.Itoa(level))
	return cmd
}

// startTree starts a root process with the given number of levels below it and returns their pids.
func startTree(t *testing.T, levels int) (int32, []int32) {
	t.Helper()
	root := helperTree(levels)
	out, err := root.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, root.Start())
	var pids []int32
	t.Cleanup(func() {
		for _, pid := range pids {
			_ = syscall.Kill(int(pid), syscall.SIGKILL)
		}
		_ = root.Process.Kill()
		_ = root.Wait()
	})
	lines := bufio.NewScanner(out)
	for len(pids) < levels && lines.Scan() {
		var pid int32
		if _, err := fmt.Sscanf(lines.Text(), "pid %d", &pid); err == nil {
			pids = append(pids, pid)
		}
	}
	require.Len(t, pids, levels)
	return int32(root.Process.Pid), pids // #nosec G115 -- PID fits in int32
}

func descendantPIDs(pid int32) []int32 {
	var pids []int32
	for _, p := range Descendants(pid) {
		pids = append(pids, p.Pid)
	}
	return pids
}

func TestDescendants_FindsGrandchildInOwnGroup(t *testing.T) {
	root, want := startTree(t, 3)
	assert.ElementsMatch(t, want, descendantPIDs(root))
}

func TestDescendants_UnknownPIDIsNil(t *testing.T) {
	for _, pid := range []int32{-1, 0, 999999999} {
		assert.Nil(t, Descendants(pid), "pid %d", pid)
	}
}

func TestDescendants_ReadsTheProcessListOnce(t *testing.T) {
	reads := 0
	original := listProcessParents
	t.Cleanup(func() { listProcessParents = original })
	// 100 > 101 > 102 > 103, a second child of 101, a cycle back to 100 and an unrelated process.
	listProcessParents = func() (map[int32]int32, error) {
		reads++
		return map[int32]int32{100: 103, 101: 100, 102: 101, 103: 102, 104: 101, 200: 1}, nil
	}

	assert.ElementsMatch(t, []int32{101, 102, 103, 104}, descendantPIDs(100))
	assert.Equal(t, 1, reads)
	assert.Nil(t, descendantPIDs(999))
}

func TestKillProcessGroup_NeverSignalsInitOrSelf(t *testing.T) {
	for _, pid := range []int{-1, 0, 1, os.Getpid()} {
		assert.NoError(t, KillProcessGroup(pid), "pid %d", pid)
	}
}
