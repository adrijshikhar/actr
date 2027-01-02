package webauth

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_LocalCode(t *testing.T) {
	dir := t.TempDir()
	maker, user := Open(dir, ""), Open(dir, "")
	code, err := maker.NewLocalCode()
	require.NoError(t, err)

	raw, err := os.ReadFile(filepath.Join(dir, authFile))
	require.NoError(t, err)
	assert.NotContains(t, string(raw), code)

	login, ok, err := user.UseCode(code)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, Admin, login.Role)
	access, ok := maker.CheckSession(login.SessionID, login.Proof)
	require.True(t, ok)
	assert.Equal(t, Access{Role: Admin, Local: true}, access)

	_, ok, err = user.UseCode(code)
	require.NoError(t, err)
	assert.False(t, ok, "a code works once")

	require.NoError(t, user.LogOut(login.SessionID))
	assert.False(t, live(maker, login))

	late, err := maker.NewLocalCode()
	require.NoError(t, err)
	now := clock(user)
	*now = time.Now().Add(61 * time.Second)
	_, ok, err = user.UseCode(late)
	require.NoError(t, err)
	assert.False(t, ok, "expired")
}

func TestStore_LocalGrantsRefused(t *testing.T) {
	dir := t.TempDir()
	local, remote := Open(dir, ""), Open(dir, "")
	remote.NoLocal = true
	code, err := local.NewLocalCode()
	require.NoError(t, err)

	_, ok, err := remote.UseCode(code)
	require.NoError(t, err)
	assert.False(t, ok)

	login, ok, err := local.UseCode(code)
	require.NoError(t, err)
	require.True(t, ok, "the refusal does not use the code up")
	assert.False(t, live(remote, login))
	assert.True(t, live(local, login))
}
