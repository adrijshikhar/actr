//go:build !android

package driver

import (
	"context"
	"os/exec"
)

// CommandContext returns an exec.Cmd suitable for the host platform.
// On non-Android platforms this delegates directly to os/exec.CommandContext.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, name, args...)
}
