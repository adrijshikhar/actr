//go:build unix

package engine

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/driver/host"
	"github.com/adrijshikhar/actr/internal/platform"
	"github.com/adrijshikhar/actr/internal/protocol"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecuteJob_BackgroundProgramLivesUntilJobEnd(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		t.Run("cancelled="+strconv.FormatBool(cancelled), func(t *testing.T) {
			old := platform.BackgroundOutputWait
			platform.BackgroundOutputWait = 200 * time.Millisecond
			t.Cleanup(func() { platform.BackgroundOutputWait = old })

			dir := t.TempDir()
			pidFile, seen := filepath.Join(dir, "pid"), filepath.Join(dir, "seen")
			pid := func() int {
				data, _ := os.ReadFile(pidFile)
				n, _ := strconv.Atoi(strings.TrimSpace(string(data)))
				return n
			}
			t.Cleanup(func() {
				if p := pid(); p > 1 {
					_ = syscall.Kill(p, syscall.SIGKILL)
				}
			})

			second := "kill -0 $(cat " + pidFile + ") && touch " + seen + "\n"
			if cancelled {
				second += "sleep 30\n"
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			if cancelled {
				go func() {
					for ctx.Err() == nil {
						if _, err := os.Stat(seen); err == nil {
							cancel()
						}
						time.Sleep(time.Millisecond)
					}
				}()
			}

			resp, err := NewCoordinator(host.NewDriver(), nil, t.TempDir()).ExecuteJob(ctx, &protocol.JobSpecification{
				JobID: "j", PlanID: "p", Steps: []protocol.JobStep{
					{ID: "start", Script: "(i=0; while [ $i -lt 600 ]; do i=$((i+1)); echo tick; sleep 0.05; done) &\necho $! > " + pidFile + "\n"},
					{ID: "use", Script: second},
				}}, "", "")
			require.NotNil(t, resp)
			if cancelled {
				assert.Equal(t, "cancelled", resp.Conclusion)
			} else {
				require.NoError(t, err)
				assert.Equal(t, "success", resp.Conclusion)
			}
			assert.FileExists(t, seen, "the second step did not see the program")
			require.Greater(t, pid(), 1)
			assert.Eventually(t, func() bool { return errors.Is(syscall.Kill(pid(), 0), syscall.ESRCH) },
				3*time.Second, 10*time.Millisecond, "the program outlived the job")
		})
	}
}
