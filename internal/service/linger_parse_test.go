//go:build !windows

package service

import (
	"context"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestParseLinger(t *testing.T) {
	cases := []struct {
		script  string
		enabled bool
		wantErr bool
	}{
		{"echo yes", true, false},
		{"echo 'some warning' >&2; echo yes", true, false},
		{"echo no", false, false},
		{"echo 'Failed to get user: User ID 1000 is not logged in or lingering' >&2; exit 1", false, false},
		{"echo 'Failed to connect to bus' >&2; exit 1", false, true},
	}
	for _, tc := range cases {
		enabled, err := parseLinger(exec.CommandContext(context.Background(), "sh", "-c", tc.script))
		assert.Equal(t, tc.enabled, enabled, tc.script)
		assert.Equal(t, tc.wantErr, err != nil, tc.script)
	}

	enabled, err := parseLinger(exec.CommandContext(context.Background(), "actr-test-no-such-loginctl"))
	assert.Error(t, err)
	assert.False(t, enabled)
}
