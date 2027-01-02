//go:build linux && !android

package service

import (
	"context"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLinger(t *testing.T) {
	orig := execCommand
	defer func() { execCommand = orig }()

	cases := []struct {
		script  string
		enabled bool
		wantErr bool
	}{
		{"echo yes", true, false},
		{"echo no", false, false},
		{"echo 'Failed to get user: User ID 1000 is not logged in or lingering' >&2; exit 1", false, false},
		{"echo 'Failed to connect to bus' >&2; exit 1", false, true},
	}
	for _, tc := range cases {
		execCommand = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
			return exec.CommandContext(ctx, "sh", "-c", tc.script)
		}
		username, enabled, err := Linger(context.Background())
		assert.NotEmpty(t, username, tc.script)
		assert.Equal(t, tc.enabled, enabled, tc.script)
		assert.Equal(t, tc.wantErr, err != nil, tc.script)
	}

	execCommand = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "actr-test-no-such-loginctl")
	}
	_, enabled, err := Linger(context.Background())
	assert.Error(t, err)
	assert.False(t, enabled)
}
