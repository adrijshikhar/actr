package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/webauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var accessKeyPattern = regexp.MustCompile(`actr_key_[a-z2-7]{52}`)

func runKeys(t *testing.T, dir, input string, args ...string) (string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	cmd := newRootCmd(&out, &errOut)
	cmd.SetIn(strings.NewReader(input))
	cmd.SetArgs(append([]string{"keys", "--config-dir", dir}, args...))
	err := cmd.Execute()
	return out.String(), err
}

func mustRunKeys(t *testing.T, dir, input string, args ...string) string {
	t.Helper()
	out, err := runKeys(t, dir, input, args...)
	require.NoError(t, err)
	return out
}

func TestKeysCreateListRotateRevoke(t *testing.T) {
	t.Setenv("ACTR_WEB_TOKEN", "")
	dir := t.TempDir()

	out := mustRunKeys(t, dir, "", "create", "my-agent")
	assert.Contains(t, out, `Access key "my-agent", observer (shown one time, save it now):`)
	old := accessKeyPattern.FindString(out)
	require.NotEmpty(t, old)
	out = mustRunKeys(t, dir, "", "create", "boss", "--role", "admin", "--expires", "90d")
	assert.Contains(t, out, `Access key "boss", admin (`)

	out = mustRunKeys(t, dir, "", "list")
	assert.NotContains(t, out, webauth.KeyPrefix)
	assert.Regexp(t, `NAME +ROLE +CREATED +EXPIRES +LAST USED`, out)
	var listed struct {
		Keys []webauth.Key `json:"keys"`
	}
	require.NoError(t, json.Unmarshal([]byte(mustRunKeys(t, dir, "", "list", "--json")), &listed))
	require.Len(t, listed.Keys, 2)
	assert.Equal(t, "boss", listed.Keys[0].Name)
	// The dates come from the keys, so a run across midnight still passes.
	date := func(at time.Time) string { return at.Local().Format(time.DateOnly) }
	boss, agent := listed.Keys[0], listed.Keys[1]
	assert.Equal(t, 90*24*time.Hour, boss.Expires.Sub(boss.Created))
	assert.Regexp(t, `boss +admin +`+date(boss.Created)+` +`+date(boss.Expires)+` +never`, out)
	assert.Regexp(t, `my-agent +observer +`+date(agent.Created)+` +never +never`, out)

	out = mustRunKeys(t, dir, "", "rotate", "my-agent", "--yes")
	assert.Contains(t, out, `Access key "my-agent", observer (`)
	fresh := accessKeyPattern.FindString(out)
	require.NotEmpty(t, fresh)
	assert.NotEqual(t, old, fresh)

	assert.Contains(t, mustRunKeys(t, dir, "", "revoke", "my-agent", "--yes"), `Access key "my-agent" revoked.`)
	store, err := openKeyStore(dir)
	require.NoError(t, err)
	_, ok := store.CheckKey(fresh)
	assert.False(t, ok)
}

func TestKeysListEmptyAsJSON(t *testing.T) {
	t.Setenv("ACTR_WEB_TOKEN", "")
	assert.JSONEq(t, `{"keys":[]}`, mustRunKeys(t, t.TempDir(), "", "list", "--json"))
}

func TestKeysRejectBadInput(t *testing.T) {
	t.Setenv("ACTR_WEB_TOKEN", "")
	dir := t.TempDir()
	for _, args := range [][]string{
		{"create", "a", "--role", "owner"},
		{"create", "a", "--expires", "90"},
		{"create", "a", "--expires", "0d"},
		{"create", "a", "--expires", "3651d"},
		{"rotate", "nobody", "--yes"},
		{"revoke", "nobody", "--yes"},
	} {
		_, err := runKeys(t, dir, "", args...)
		assert.Error(t, err, "%v", args)
	}
	assert.NoFileExists(t, filepath.Join(dir, "auth.json"))
}

func TestKeysAskBeforeRotateAndRevoke(t *testing.T) {
	t.Setenv("ACTR_WEB_TOKEN", "")
	dir := t.TempDir()
	key := accessKeyPattern.FindString(mustRunKeys(t, dir, "", "create", "one"))
	mustRunKeys(t, dir, "", "create", "two")

	setTerminal(t, true)
	out := mustRunKeys(t, dir, "n\n", "rotate", "one")
	assert.Contains(t, out, `Rotate access key "one"? The old key stops at once.`)
	assert.Contains(t, out, "Nothing changed.")
	out = mustRunKeys(t, dir, "\n", "revoke", "one")
	assert.Contains(t, out, `Revoke access key "one"?`)
	assert.NotContains(t, out, "last key")
	assert.Contains(t, out, "Nothing changed.")
	assert.Contains(t, mustRunKeys(t, dir, "", "revoke", "one"), "Nothing changed.")

	setTerminal(t, false)
	for _, verb := range []string{"rotate", "revoke"} {
		_, err := runKeys(t, dir, "y\n", verb, "one")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "add --yes to do this without a terminal")
	}
	store, err := openKeyStore(dir)
	require.NoError(t, err)
	_, ok := store.CheckKey(key)
	assert.True(t, ok)

	setTerminal(t, true)
	mustRunKeys(t, dir, "y\n", "revoke", "two")
	out = mustRunKeys(t, dir, "y\n", "revoke", "one")
	assert.Contains(t, out, `"one" is the last key that can log in. Revoke it?`)
	assert.Contains(t, out, `Access key "one" revoked.`)
}

func TestKeysSetting(t *testing.T) {
	t.Setenv("ACTR_WEB_TOKEN", "")
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "web.yaml"), []byte("auth_token: filetoken\n"), 0o600))

	assert.Regexp(t, `\(setting\) +admin +- +never +never`, mustRunKeys(t, dir, "", "list"))
	setTerminal(t, false)
	for _, verb := range []string{"rotate", "revoke"} {
		_, err := runKeys(t, dir, "", verb, webauth.SettingName)
		require.ErrorIs(t, err, webauth.ErrSettingKey)
		assert.Contains(t, err.Error(), "ACTR_WEB_TOKEN")
	}
	// The setting can log in, so no other key is the last one.
	mustRunKeys(t, dir, "", "create", "one")
	setTerminal(t, true)
	assert.NotContains(t, mustRunKeys(t, dir, "n\n", "revoke", "one"), "last key")
}

func TestKeysDoNotOverwriteDamagedFile(t *testing.T) {
	t.Setenv("ACTR_WEB_TOKEN", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "auth.json")
	require.NoError(t, os.WriteFile(path, []byte("{oops"), 0o600))

	for _, args := range [][]string{{"create", "a"}, {"rotate", "a", "--yes"}, {"revoke", "a", "--yes"}, {"list"}} {
		_, err := runKeys(t, dir, "", args...)
		require.Error(t, err, "%v", args)
		assert.Contains(t, err.Error(), "auth.json")
	}
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "{oops", string(data))
}

// onRead runs fn before the first answer is read, which is while the question waits.
type onRead struct {
	fn func()
	in io.Reader
}

func (r *onRead) Read(p []byte) (int, error) {
	if r.fn != nil {
		r.fn()
		r.fn = nil
	}
	return r.in.Read(p)
}

func runKeysWhileAsked(t *testing.T, dir, input string, meanwhile func(), args ...string) string {
	t.Helper()
	var out bytes.Buffer
	cmd := newRootCmd(&out, &out)
	cmd.SetIn(&onRead{fn: meanwhile, in: strings.NewReader(input)})
	cmd.SetArgs(append([]string{"keys", "--config-dir", dir}, args...))
	require.NoError(t, cmd.Execute())
	return out.String()
}

func TestKeysRotateShowsTheRoleItKept(t *testing.T) {
	t.Setenv("ACTR_WEB_TOKEN", "")
	dir := t.TempDir()
	mustRunKeys(t, dir, "", "create", "one")
	setTerminal(t, true)

	out := runKeysWhileAsked(t, dir, "y\n", func() {
		store, err := openKeyStore(dir)
		require.NoError(t, err)
		require.NoError(t, store.RevokeKey("one"))
		_, err = store.CreateKey("one", webauth.Admin, 0)
		require.NoError(t, err)
	}, "rotate", "one")
	assert.Contains(t, out, `Access key "one", admin (`)
}

func TestKeysRevokeAsksAgainWhenItBecameTheLast(t *testing.T) {
	t.Setenv("ACTR_WEB_TOKEN", "")
	for answers, left := range map[string]int{"y\nn\n": 1, "y\ny\n": 0} {
		dir := t.TempDir()
		mustRunKeys(t, dir, "", "create", "one")
		mustRunKeys(t, dir, "", "create", "two")
		setTerminal(t, true)

		store, err := openKeyStore(dir)
		require.NoError(t, err)
		out := runKeysWhileAsked(t, dir, answers, func() {
			require.NoError(t, store.RevokeKey("two"))
		}, "revoke", "one")
		assert.Contains(t, out, `"one" is the last key that can log in. Revoke it?`)
		keys, err := store.Keys()
		require.NoError(t, err)
		assert.Len(t, keys, left, "answers %q", answers)
	}
}

func TestKeysShellTokenAndTheManagedDashboard(t *testing.T) {
	newWebInstallFake(t)
	dir := t.TempDir()
	t.Setenv("ACTR_WEB_TOKEN", "envtoken")
	mustRunKeys(t, dir, "", "create", "one")
	setTerminal(t, true)

	webStatusFunc = func() (string, error) { return "not installed", nil }
	assert.NotContains(t, mustRunKeys(t, dir, "n\n", "revoke", "one"), "last key")
	webStatusFunc = func() (string, error) { return "running", nil }
	assert.Contains(t, mustRunKeys(t, dir, "n\n", "revoke", "one"), "last key")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "web.yaml"), []byte("auth_token: filetoken\n"), 0o600))
	assert.NotContains(t, mustRunKeys(t, dir, "n\n", "revoke", "one"), "last key")
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

func TestKeysFailWhenTheKeyCannotBeShown(t *testing.T) {
	t.Setenv("ACTR_WEB_TOKEN", "")
	dir := t.TempDir()
	run := func(args ...string) error {
		cmd := newRootCmd(fullDisk{}, io.Discard)
		cmd.SetArgs(append([]string{"keys", "--config-dir", dir}, args...))
		return cmd.Execute()
	}
	require.ErrorContains(t, run("create", "one"), "no space left")
	err := run("rotate", "one", "--yes")
	require.ErrorContains(t, err, "no space left")
	assert.ErrorContains(t, err, "the old key no longer works")
	assert.ErrorContains(t, err, "run this command again")
	assert.NotContains(t, err.Error(), webauth.KeyPrefix)

	store, err := openKeyStore(t.TempDir())
	require.NoError(t, err)
	_, err = printFirstKey(fullDisk{}, store)
	require.ErrorContains(t, err, "actr keys rotate main")
}

func TestFormatLastUsed(t *testing.T) {
	now := time.Now()
	assert.Equal(t, "never", formatLastUsed(time.Time{}, now))
	for ago, want := range map[time.Duration]string{
		30 * time.Second: "just now",
		time.Minute:      "1 minute ago",
		59 * time.Minute: "59 minutes ago",
		2 * time.Hour:    "2 hours ago",
		49 * time.Hour:   "2 days ago",
	} {
		assert.Equal(t, want, formatLastUsed(now.Add(-ago), now))
	}
}
