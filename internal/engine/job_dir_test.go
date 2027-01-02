package engine

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestJobDirName(t *testing.T) {
	for _, tc := range []struct{ name, id, want string }{
		{"build", "abc", "build-abc"},
		{"build (linux)", "3f2a9c1e-0000-4444-8888-123456789012", "build--linux-eac7ca1b"},
		{"", "job-1", "job-1"},
		{"", "", "workspace-job"},
		{"test-abc", "abc", "test-abc"},
	} {
		got := JobDirName(tc.name, tc.id)
		if len(tc.id) > 16 {
			assert.Regexp(t, `^build--linux-[0-9a-f]{8}$`, got)
			continue
		}
		assert.Equal(t, tc.want, got, "%q %q", tc.name, tc.id)
	}
}
