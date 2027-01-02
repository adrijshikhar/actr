package webauth

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRoles(t *testing.T) {
	r, err := ParseRole("observer")
	require.NoError(t, err)
	assert.Equal(t, Observer, r)
	_, err = ParseRole("root")
	require.Error(t, err)
	assert.True(t, Admin.Allows(Observer))
	assert.True(t, Admin.Allows(Admin))
	assert.True(t, Observer.Allows(Observer))
	assert.True(t, Observer.Allows(""))
	assert.False(t, Observer.Allows(Admin))
	assert.False(t, Role("root").Allows(Observer))
	assert.False(t, Role("").Allows(""))
	assert.False(t, Admin.Allows("root"))
}
