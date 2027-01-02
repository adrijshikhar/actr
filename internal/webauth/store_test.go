package webauth

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// clock makes a store use a time that the test moves.
func clock(s *Store) *time.Time {
	t := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return t }
	return &t
}

func newKey(t *testing.T, s *Store, name string, role Role, lifetime time.Duration) string {
	t.Helper()
	key, err := s.CreateKey(name, role, lifetime)
	require.NoError(t, err)
	return key
}

func logIn(t *testing.T, s *Store, key string) Login {
	t.Helper()
	l, ok, err := s.LogIn(key)
	require.NoError(t, err)
	require.True(t, ok)
	return l
}

func live(s *Store, l Login) bool {
	_, ok := s.CheckSession(l.SessionID, l.Proof)
	return ok
}

func readAuth(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "auth.json"))
	require.NoError(t, err)
	return string(data)
}

func TestKeyIsShownOnceAndStoredAsHash(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fresh")
	s := Open(dir, "")
	key := newKey(t, s, "laptop", Observer, 0)
	assert.Regexp(t, regexp.MustCompile(`^actr_key_[a-z2-7]{52}$`), key)

	info, err := os.Stat(filepath.Join(dir, "auth.json"))
	require.NoError(t, err)
	if os.PathSeparator == '/' {
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	}
	l := logIn(t, s, key)
	code, err := s.NewCode(key)
	require.NoError(t, err)
	file := readAuth(t, dir)
	for _, secret := range []string{key, l.SessionID, l.Proof, code} {
		require.NotEmpty(t, secret)
		assert.NotContains(t, file, secret)
	}

	access, ok := s.CheckKey(key)
	assert.True(t, ok)
	assert.Equal(t, Access{KeyName: "laptop", Role: Observer}, access)
	access, ok = s.CheckSession(l.SessionID, l.Proof)
	assert.True(t, ok)
	assert.Equal(t, Access{KeyName: "laptop", Role: Observer}, access)
	assert.Equal(t, Observer, l.Role)
	for _, bad := range [][2]string{{l.SessionID, "x"}, {"x", l.Proof}, {"", ""}, {l.Proof, l.SessionID}} {
		_, ok := s.CheckSession(bad[0], bad[1])
		assert.False(t, ok)
	}
	for _, bad := range []string{"", "x", key + "a"} {
		_, ok := s.CheckKey(bad)
		assert.False(t, ok)
		_, ok, err := s.LogIn(bad)
		require.NoError(t, err)
		assert.False(t, ok)
		_, err = s.NewCode(bad)
		assert.Error(t, err)
	}
}

func TestCreateKeyRejectsBadInput(t *testing.T) {
	s := Open("", "")
	newKey(t, s, "a", Admin, 0)
	_, err := s.CreateKey("a", Admin, 0)
	require.ErrorIs(t, err, ErrNameTaken)
	for _, name := range []string{"", SettingName, "a b", "x\x1b[2J"} {
		_, err := s.CreateKey(name, Admin, 0)
		assert.Error(t, err, "name %q", name)
	}
	_, err = s.CreateKey("b", "root", 0)
	assert.Error(t, err)
	_, err = s.CreateKey("b", Admin, -time.Second)
	assert.Error(t, err)
	require.ErrorIs(t, s.RevokeKey("none"), ErrNoSuchKey)
	_, err = s.RotateKey("none")
	require.ErrorIs(t, err, ErrNoSuchKey)
}

func TestMemoryOnlyStore(t *testing.T) {
	t.Chdir(t.TempDir())
	s := Open("", "")
	key := newKey(t, s, "a", Admin, 0)
	l := logIn(t, s, key)
	assert.True(t, live(s, l))
	require.NoError(t, s.LogOut(l.SessionID))
	assert.False(t, live(s, l))
	entries, err := os.ReadDir(".")
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestFirstKey(t *testing.T) {
	s := Open(t.TempDir(), "")
	key, err := s.CreateFirstKey()
	require.NoError(t, err)
	access, ok := s.CheckKey(key)
	require.True(t, ok)
	assert.Equal(t, Access{KeyName: "main", Role: Admin}, access)
	again, err := s.CreateFirstKey()
	require.NoError(t, err)
	assert.Empty(t, again)

	dir := t.TempDir()
	none, err := Open(dir, "x").CreateFirstKey()
	require.NoError(t, err)
	assert.Empty(t, none)
	assert.NoFileExists(t, filepath.Join(dir, "auth.json"))
}

func TestSessionEndsWithItsKey(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir, "old")
	now := clock(s)
	rotated := logIn(t, s, newKey(t, s, "rotated", Admin, 0))
	revoked := logIn(t, s, newKey(t, s, "revoked", Admin, 0))
	expired := logIn(t, s, newKey(t, s, "expired", Admin, time.Hour))
	kept := logIn(t, s, newKey(t, s, "kept", Admin, 0))
	setting := logIn(t, s, "old")

	_, err := s.RotateKey("rotated")
	require.NoError(t, err)
	require.NoError(t, s.RevokeKey("revoked"))
	*now = now.Add(time.Hour)

	assert.False(t, live(s, rotated))
	assert.False(t, live(s, revoked))
	assert.False(t, live(s, expired))
	assert.True(t, live(s, kept))
	assert.True(t, live(s, setting))

	other := Open(dir, "new")
	other.now = s.now
	assert.False(t, live(other, setting))
	assert.True(t, live(other, kept))
	// A store without the setting must not drop its sessions when it writes.
	cli := Open(dir, "")
	cli.now = s.now
	newKey(t, cli, "more", Observer, 0)
	assert.True(t, live(s, setting))
}

func TestLogOutEndsOneSession(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir, "")
	key := newKey(t, s, "a", Admin, 0)
	first, second := logIn(t, s, key), logIn(t, s, key)
	require.NoError(t, s.LogOut(first.SessionID))
	require.NoError(t, s.LogOut("unknown"))
	assert.False(t, live(Open(dir, ""), first))
	assert.True(t, live(Open(dir, ""), second))
}

func TestRotateKeepsRoleAndLifetime(t *testing.T) {
	const day = 24 * time.Hour
	s := Open(t.TempDir(), "")
	now := clock(s)
	old := newKey(t, s, "a", Observer, 90*day)
	_, ok := s.CheckKey(old)
	require.True(t, ok)

	*now = now.Add(80 * day)
	_, err := s.RotateKey("a")
	require.NoError(t, err)
	key, err := s.RotateKey("a")
	require.NoError(t, err)

	keys, err := s.Keys()
	require.NoError(t, err)
	require.Len(t, keys, 1)
	assert.Equal(t, Observer, keys[0].Role)
	assert.True(t, keys[0].Created.Equal(*now))
	assert.True(t, keys[0].Expires.Equal(now.Add(90*day)))
	assert.True(t, keys[0].LastUsed.IsZero())
	_, ok = s.CheckKey(old)
	assert.False(t, ok)
	_, ok = s.CheckKey(key)
	assert.True(t, ok)
}

func TestSessionExpiresAfter30Days(t *testing.T) {
	s := Open(t.TempDir(), "")
	now := clock(s)
	key := newKey(t, s, "a", Admin, 0)
	l := logIn(t, s, key)
	assert.True(t, l.Expires.Equal(now.Add(30*24*time.Hour)))
	*now = now.Add(30*24*time.Hour - time.Second)
	assert.True(t, live(s, l))
	*now = now.Add(time.Second)
	assert.False(t, live(s, l))
}

func TestCodeWorksOnceFor60Seconds(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir, "")
	now := clock(s)
	key := newKey(t, s, "a", Observer, 0)

	code, err := s.NewCode(key)
	require.NoError(t, err)
	*now = now.Add(59 * time.Second)
	l, ok, err := s.UseCode(code)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, Observer, l.Role)
	assert.True(t, live(s, l))
	_, ok, err = s.UseCode(code)
	require.NoError(t, err)
	assert.False(t, ok)

	late, err := s.NewCode(key)
	require.NoError(t, err)
	*now = now.Add(time.Minute)
	_, ok, err = s.UseCode(late)
	require.NoError(t, err)
	assert.False(t, ok)

	dead, err := s.NewCode(key)
	require.NoError(t, err)
	require.NoError(t, s.RevokeKey("a"))
	_, ok, err = s.UseCode(dead)
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestSettingKey(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir, "secret-setting")
	newKey(t, s, "b", Observer, 0)
	newKey(t, s, "a", Observer, 0)
	keys, err := s.Keys()
	require.NoError(t, err)
	require.Len(t, keys, 3)
	assert.Equal(t, Key{Name: SettingName, Role: Admin, Setting: true}, keys[0])
	assert.Equal(t, []string{"a", "b"}, []string{keys[1].Name, keys[2].Name})

	access, ok := s.CheckKey("secret-setting")
	assert.True(t, ok)
	assert.Equal(t, Access{KeyName: SettingName, Role: Admin}, access)
	assert.True(t, live(s, logIn(t, s, "secret-setting")))
	assert.NotContains(t, readAuth(t, dir), "secret-setting")
	assert.NotContains(t, readAuth(t, dir), SettingName)

	_, err = s.RotateKey(SettingName)
	require.ErrorIs(t, err, ErrSettingKey)
	require.ErrorIs(t, s.RevokeKey(SettingName), ErrSettingKey)
}

func TestDamagedFile(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir, "set")
	key := newKey(t, s, "a", Admin, 0)
	before := logIn(t, s, key)
	path := filepath.Join(dir, "auth.json")
	require.NoError(t, os.WriteFile(path, []byte("{oops"), 0o600))

	_, ok := s.CheckKey(key)
	assert.False(t, ok)
	assert.False(t, live(s, before))
	_, ok, err := s.LogIn(key)
	require.NoError(t, err)
	assert.False(t, ok)
	_, err = s.Keys()
	require.ErrorContains(t, err, "auth.json")
	_, err = s.CreateKey("b", Admin, 0)
	require.ErrorContains(t, err, "auth.json")
	_, err = s.RotateKey("a")
	require.ErrorContains(t, err, "auth.json")
	require.ErrorContains(t, s.RevokeKey("a"), "auth.json")
	_, err = s.CreateFirstKey()
	require.ErrorContains(t, err, "auth.json")
	require.ErrorContains(t, s.LogOut(before.SessionID), "auth.json")

	l := logIn(t, s, "set")
	assert.True(t, live(s, l))
	code, err := s.NewCode("set")
	require.NoError(t, err)
	fromCode, ok, err := s.UseCode(code)
	require.NoError(t, err)
	require.True(t, ok)
	assert.True(t, live(s, fromCode))
	_, ok, err = s.UseCode(code)
	require.NoError(t, err)
	assert.False(t, ok)
	require.NoError(t, s.LogOut(l.SessionID))
	assert.False(t, live(s, l))
	assert.Equal(t, "{oops", readAuth(t, dir))

	// Repaired by removing it: the store reads again without a restart.
	require.NoError(t, os.Remove(path))
	newKey(t, s, "c", Admin, 0)
	assert.True(t, live(s, fromCode))
}

func TestTwoStoresLoseNothing(t *testing.T) {
	dir := t.TempDir()
	cli, server := Open(dir, ""), Open(dir, "s")
	logins := make([]Login, 20)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range logins {
			_, err := cli.CreateKey(fmt.Sprintf("k%d", i), Observer, 0)
			assert.NoError(t, err)
		}
	}()
	go func() {
		defer wg.Done()
		for i := range logins {
			l, ok, err := server.LogIn("s")
			assert.NoError(t, err)
			assert.True(t, ok)
			logins[i] = l
		}
	}()
	wg.Wait()
	keys, err := cli.Keys()
	require.NoError(t, err)
	assert.Len(t, keys, 20)
	for _, l := range logins {
		assert.True(t, live(server, l))
	}
}

func TestLastUsedWrittenEveryFiveMinutes(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir, "")
	now := clock(s)
	start := *now
	key := newKey(t, s, "a", Admin, 0)
	lastUsed := func() time.Time {
		keys, err := s.Keys()
		require.NoError(t, err)
		return keys[0].LastUsed
	}
	assert.True(t, lastUsed().IsZero())
	s.CheckKey(key)
	assert.True(t, lastUsed().Equal(start))
	*now = start.Add(5*time.Minute - time.Second)
	s.CheckKey(key)
	assert.True(t, lastUsed().Equal(start))
	*now = start.Add(5 * time.Minute)
	l := logIn(t, s, key)
	assert.True(t, lastUsed().Equal(*now))
	*now = start.Add(10 * time.Minute)
	assert.True(t, live(s, l))
	assert.True(t, lastUsed().Equal(*now))

	if os.PathSeparator != '/' || os.Geteuid() == 0 {
		return
	}
	require.NoError(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	*now = start.Add(time.Hour)
	_, ok := s.CheckKey(key)
	assert.True(t, ok)
	assert.True(t, live(s, l))
}

func TestSettingKeyLastUsed(t *testing.T) {
	dir := t.TempDir()
	// A file from before this field loads as it is.
	require.NoError(t, os.WriteFile(filepath.Join(dir, "auth.json"), []byte("{}"), 0o600))
	s := Open(dir, "secret-setting")
	now := clock(s)
	start := *now
	lastUsed := func() time.Time {
		keys, err := Open(dir, "secret-setting").Keys()
		require.NoError(t, err)
		return keys[0].LastUsed
	}
	assert.True(t, lastUsed().IsZero())
	s.CheckKey("secret-setting")
	assert.True(t, lastUsed().Equal(start))
	*now = start.Add(5*time.Minute - time.Second)
	s.CheckKey("secret-setting")
	assert.True(t, lastUsed().Equal(start))
	*now = start.Add(5 * time.Minute)
	l := logIn(t, s, "secret-setting")
	assert.True(t, lastUsed().Equal(*now))
	*now = start.Add(10 * time.Minute)
	assert.True(t, live(s, l))
	assert.True(t, lastUsed().Equal(*now))
	assert.NotContains(t, readAuth(t, dir), "secret-setting")

	other, err := Open(dir, "new-setting").Keys()
	require.NoError(t, err)
	assert.True(t, other[0].LastUsed.IsZero(), "another token was never used")
}

func TestFirstKeyWhenAllKeysExpired(t *testing.T) {
	s := Open(t.TempDir(), "")
	now := clock(s)
	old := logIn(t, s, newKey(t, s, "main", Admin, time.Hour))
	newKey(t, s, "other", Observer, time.Hour)
	*now = now.Add(time.Hour)

	key, err := s.CreateFirstKey()
	require.NoError(t, err)
	access, ok := s.CheckKey(key)
	require.True(t, ok)
	assert.Equal(t, Access{KeyName: "main", Role: Admin}, access)
	assert.False(t, live(s, old))
	keys, err := s.Keys()
	require.NoError(t, err)
	require.Len(t, keys, 2)
	assert.Equal(t, []string{"main", "other"}, []string{keys[0].Name, keys[1].Name})
}

func TestRotateReportsTheStoredKey(t *testing.T) {
	s := Open(t.TempDir(), "")
	newKey(t, s, "a", Observer, 0)
	_, rotated, err := s.Rotate("a")
	require.NoError(t, err)
	assert.Equal(t, Observer, rotated.Role)
	assert.Equal(t, "a", rotated.Name)
}

func TestRevokeKeepingOne(t *testing.T) {
	s := Open(t.TempDir(), "")
	now := clock(s)
	newKey(t, s, "old", Admin, time.Hour)
	newKey(t, s, "a", Admin, 0)
	newKey(t, s, "b", Admin, 0)
	*now = now.Add(time.Hour)

	require.NoError(t, s.RevokeKeyKeepingOne("a", true))
	require.ErrorIs(t, s.RevokeKeyKeepingOne("b", true), ErrLastKey)
	require.NoError(t, s.RevokeKeyKeepingOne("old", true), "an expired key is never the last one")
	require.ErrorIs(t, s.RevokeKeyKeepingOne("none", true), ErrNoSuchKey)

	withSetting := Open(t.TempDir(), "set")
	newKey(t, withSetting, "a", Admin, 0)
	require.ErrorIs(t, withSetting.RevokeKeyKeepingOne("a", false), ErrLastKey)
	require.NoError(t, withSetting.RevokeKeyKeepingOne("a", true))
}

func TestLinkedFileIsLockedWhereItIs(t *testing.T) {
	shared, dir := t.TempDir(), t.TempDir()
	target := filepath.Join(shared, "auth.json")
	require.NoError(t, os.WriteFile(target, []byte("{}"), 0o600))
	if err := os.Symlink(target, filepath.Join(dir, "auth.json")); err != nil {
		t.Skipf("no symlinks here: %v", err)
	}
	newKey(t, Open(dir, ""), "a", Admin, 0)
	assert.FileExists(t, filepath.Join(shared, "auth.lock"))
	assert.NoFileExists(t, filepath.Join(dir, "auth.lock"))
}
