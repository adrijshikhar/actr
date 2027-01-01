package platform

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsBlockedHostEnv(t *testing.T) {
	blocked := []string{
		"AWS_SECRET_ACCESS_KEY",
		"aws_profile",
		" LD_PRELOAD ",
		"DYLD_INSERT_LIBRARIES",
		"AZURE_CLIENT_SECRET",
		"ACTR_TOKEN",
		"GIT_CONFIG_GLOBAL",
		"GITHUB_TOKEN",
		"gh_token",
		"SSH_AUTH_SOCK",
		"NODE_OPTIONS",
		"HOMEBREW_GITHUB_API_TOKEN",
		"NPM_TOKEN",
		"DOCKER_AUTH_CONFIG",
		"GOOGLE_APPLICATION_CREDENTIALS",
		"PYTHONPATH",
		"PYTHONSTARTUP",
		"BASH_ENV",
		"ENV",
		"IFS",
		"SHELLOPTS",
		"BASHOPTS",
		"GIT_SSH_COMMAND",
		"GIT_ASKPASS",
		"GIT_EXEC_PATH",
		"RUBYOPT",
		"PERL5OPT",
		"JAVA_TOOL_OPTIONS",
	}
	for _, key := range blocked {
		assert.True(t, IsBlockedHostEnv(key), "expected %q to be blocked", key)
	}

	allowed := []string{"PATH", "HOME", "LANG", "AWSOME", "GITHUB_REPOSITORY", "RUNNER_TEMP"}
	for _, key := range allowed {
		assert.False(t, IsBlockedHostEnv(key), "expected %q to be allowed", key)
	}
}

func TestSanitizeHostEnv(t *testing.T) {
	raw := []string{
		"PATH=/usr/bin:/bin",
		"MALFORMED",
		"=empty-key",
		"aws_secret_access_key=secret",
		"GITHUB_TOKEN=ghp_123",
		"LD_LIBRARY_PATH=/evil",
		"SAFE=a=b",
	}

	got := SanitizeHostEnv(raw)
	assert.Equal(t, []string{"PATH=/usr/bin:/bin", "SAFE=a=b"}, got)
	assert.Empty(t, SanitizeHostEnv(nil))
}

func TestSanitizeHostEnv_TermuxPreload(t *testing.T) {
	const prefix = "/data/data/com.termux/files/usr"
	raw := []string{
		"PATH=" + prefix + "/bin",
		"LD_PRELOAD=" + prefix + "/lib/libtermux-exec.so",
		"LD_PRELOAD=" + prefix + "/lib/libtermux-exec-ld-preload.so",
		"LD_PRELOAD=/tmp/evil.so",
		"LD_PRELOAD=" + prefix + "/lib/libtermux-exec.so:/tmp/evil.so",
		"LD_PRELOAD=" + prefix + "/lib/../tmp/libtermux-exec.so",
		"LD_LIBRARY_PATH=" + prefix + "/lib",
		"AWS_SECRET_ACCESS_KEY=secret",
	}

	gotAndroid := sanitizeHostEnv(raw, "android", prefix)
	assert.Equal(t, []string{
		"PATH=" + prefix + "/bin",
		"LD_PRELOAD=" + prefix + "/lib/libtermux-exec.so",
		"LD_PRELOAD=" + prefix + "/lib/libtermux-exec-ld-preload.so",
	}, gotAndroid)

	gotLinux := sanitizeHostEnv(raw, "linux", prefix)
	assert.Equal(t, []string{
		"PATH=" + prefix + "/bin",
	}, gotLinux)

	// Non-Termux PREFIX must never allow LD_PRELOAD even on android
	gotFakePrefix := sanitizeHostEnv([]string{
		"LD_PRELOAD=/tmp/fake/lib/libtermux-exec.so",
	}, "android", "/tmp/fake")
	assert.Empty(t, gotFakePrefix)
}

func TestApplyCommandEnv_LayersAndPreserves(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "true")
	cmd.Env = []string{"PATH=/bin", "TERMUX_EXEC__PROC_SELF_EXE=/data/data/com.termux/files/usr/bin/sh"}

	base := []string{"PATH=/usr/bin", "KEEP=1", "TERMUX_EXEC__PROC_SELF_EXE=/stale/actr"}
	extra := map[string]string{
		"FOO":                        "bar",
		"KEEP":                       "2",
		"TERMUX_EXEC__PROC_SELF_EXE": "/hijack/attempt",
	}
	applyCommandEnv(cmd, base, extra, termuxSelfExeEnv)

	assert.Equal(t, []string{
		"PATH=/usr/bin",
		"KEEP=2",
		"TERMUX_EXEC__PROC_SELF_EXE=/data/data/com.termux/files/usr/bin/sh",
		"FOO=bar",
	}, cmd.Env)
	// Base slice must not be mutated
	assert.Equal(t, "KEEP=1", base[1])
}

func TestApplyCommandEnv_NilCmdSafe(t *testing.T) {
	assert.NotPanics(t, func() {
		ApplyCommandEnv(nil, []string{"A=1"}, map[string]string{"B": "2"})
	})
}

func TestRunnerOS(t *testing.T) {
	assert.Equal(t, runnerOSFor(runtime.GOOS), RunnerOS())

	cases := []struct {
		goos string
		want string
	}{
		{goos: "darwin", want: "macOS"},
		{goos: "linux", want: "Linux"},
		{goos: "android", want: "Android"},
		{goos: "windows", want: "Windows"},
		{goos: "freebsd", want: "freebsd"},
		{goos: "", want: ""},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, runnerOSFor(tc.goos), "goos=%q", tc.goos)
	}
}

func TestRunnerArch(t *testing.T) {
	assert.Equal(t, runnerArchFor(runtime.GOARCH), RunnerArch())

	cases := []struct {
		goarch string
		want   string
	}{
		{goarch: "amd64", want: "X64"},
		{goarch: "arm64", want: "ARM64"},
		{goarch: "386", want: "X86"},
		{goarch: "arm", want: "ARM"},
		{goarch: "riscv64", want: "RISCV64"},
		{goarch: "ppc64le", want: "PPC64LE"},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, runnerArchFor(tc.goarch), "goarch=%q", tc.goarch)
	}
}

func TestHasPathPrefix(t *testing.T) {
	sep := string(filepath.Separator)
	base := filepath.Join(sep+"work", "job")

	assert.True(t, HasPathPrefix(sep+"tmp", sep))
	assert.True(t, HasPathPrefix(base, base))
	assert.True(t, HasPathPrefix(base+sep, base))
	assert.True(t, HasPathPrefix(filepath.Join(base, "sub", "file.txt"), base))
	assert.True(t, HasPathPrefix(filepath.Join(base, "sub", "..", "other"), base+sep))
	assert.False(t, HasPathPrefix(filepath.Join(sep+"work", "job2"), base))
	assert.False(t, HasPathPrefix(filepath.Join(base, "..", "job2"), base))
}

func TestAndroidBrowserCommand(t *testing.T) {
	const url = "https://github.com/login/device"

	cmd, err := androidBrowserCommand(
		t.Context(),
		url,
		func(name string) (string, error) {
			assert.Equal(t, "termux-open-url", name)
			return "/data/data/com.termux/files/usr/bin/termux-open-url", nil
		},
		exec.CommandContext,
	)
	require.NoError(t, err)
	assert.Equal(t, "/data/data/com.termux/files/usr/bin/termux-open-url", cmd.Path)
	assert.Equal(t, []string{"/data/data/com.termux/files/usr/bin/termux-open-url", url}, cmd.Args)

	_, err = androidBrowserCommand(
		t.Context(),
		url,
		func(string) (string, error) { return "", errors.New("not found") },
		exec.CommandContext,
	)
	assert.ErrorIs(t, err, ErrHeadlessEnvironment)
}

func TestSetEnvValue_Deduplicates(t *testing.T) {
	got := SetEnvValue([]string{"A=1", "B=2", "A=old"}, "A", "new")
	assert.Equal(t, []string{"A=new", "B=2"}, got)
	assert.True(t, strings.HasPrefix(SetEnvValue(nil, "K", "V")[0], "K=V"))
}

func TestCurrentImplementsPlatform(t *testing.T) {
	p := Current()
	require.NotNil(t, p)
	assert.Equal(t, RunnerOS(), p.RunnerOS())
	assert.Equal(t, RunnerArch(), p.RunnerArch())
	cmd := p.CommandContext(context.Background(), "true")
	assert.NotNil(t, cmd)
}
