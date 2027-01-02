package update

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The folder can hold the last check of a released actr; a development build cannot install it.
func TestDevelopmentBuildAnnouncesNothing(t *testing.T) {
	m := New(t.Context(), Config{Version: "0.2.0", Development: true, ConfigDir: t.TempDir(), Executable: "/x/actr", GOOS: "linux"})
	m.set.Latest = "9.0.0"
	status, err := m.Status(t.Context())
	require.NoError(t, err)
	assert.Equal(t, "development", status.Blocked)
	assert.False(t, status.Available)
}
