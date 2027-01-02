package platform

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAvailableDiskBytes(t *testing.T) {
	dir := t.TempDir()

	avail, err := AvailableDiskBytes(dir)
	require.NoError(t, err)
	assert.Positive(t, avail)

	// Missing leaf falls back to nearest existing ancestor.
	missingLeaf := filepath.Join(dir, "does-not-exist", "nested")
	availLeaf, err := AvailableDiskBytes(missingLeaf)
	require.NoError(t, err)
	assert.Positive(t, availLeaf)

	_, err = AvailableDiskBytes("")
	assert.Error(t, err)
}
