package driver

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSanitizeFileComponent(t *testing.T) {
	assert.Equal(t, "step-1_ok", SanitizeFileComponent("step-1_ok", "fallback"))
	assert.Equal(t, "a_b_c_d_e", SanitizeFileComponent("a/b.c d:e", "fallback"))
	assert.Equal(t, "fallback", SanitizeFileComponent("", "fallback"))
	assert.Equal(t, "item", SanitizeFileComponent("", ""))

	longInput := strings.Repeat("a", 80)
	got := SanitizeFileComponent(longInput, "fallback")
	assert.Len(t, got, 64)
	assert.Equal(t, strings.Repeat("a", 64), got)
}

func TestShellArgs(t *testing.T) {
	const script = "/tmp/step.sh"

	assert.Equal(t, []string{"sh", "-e", script}, ShellArgs("", script))
	for _, sh := range []string{"sh", "bash", "dash", "ash", "zsh", "ksh", "/bin/bash", "/usr/local/bin/ZSH", `C:\msys64\usr\bin\bash`} {
		assert.Equal(t, []string{sh, "-e", script}, ShellArgs(sh, script), "POSIX shell %q should include -e", sh)
	}

	for _, sh := range []string{"pwsh", "powershell", "python3", "/usr/bin/python3", "cmd"} {
		assert.Equal(t, []string{sh, script}, ShellArgs(sh, script), "non-POSIX shell %q should omit -e", sh)
	}
}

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

func TestSanitizeHostEnvironment(t *testing.T) {
	raw := []string{
		"PATH=/usr/bin:/bin",
		"MALFORMED",
		"=empty-key",
		"aws_secret_access_key=secret",
		"GITHUB_TOKEN=ghp_123",
		"LD_LIBRARY_PATH=/evil",
		"SAFE=a=b",
	}

	got := SanitizeHostEnvironment(raw)
	assert.Equal(t, []string{"PATH=/usr/bin:/bin", "SAFE=a=b"}, got)
	assert.Empty(t, SanitizeHostEnvironment(nil))
}

func TestSanitizeHostEnvironment_TermuxPreload(t *testing.T) {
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

	gotAndroid := sanitizeHostEnvironment(raw, "android", prefix)
	assert.Equal(t, []string{
		"PATH=" + prefix + "/bin",
		"LD_PRELOAD=" + prefix + "/lib/libtermux-exec.so",
		"LD_PRELOAD=" + prefix + "/lib/libtermux-exec-ld-preload.so",
	}, gotAndroid)

	gotLinux := sanitizeHostEnvironment(raw, "linux", prefix)
	assert.Equal(t, []string{
		"PATH=" + prefix + "/bin",
	}, gotLinux)

	// Non-Termux PREFIX must never allow LD_PRELOAD even on android
	gotFakePrefix := sanitizeHostEnvironment([]string{
		"LD_PRELOAD=/tmp/fake/lib/libtermux-exec.so",
	}, "android", "/tmp/fake")
	assert.Empty(t, gotFakePrefix)
}

func TestRunnerOS(t *testing.T) {
	assert.Equal(t, runnerOSFor(runtime.GOOS), RunnerOS())

	cases := []struct {
		goos string
		want string
	}{
		{goos: "darwin", want: "macOS"},
		{goos: "linux", want: "Linux"},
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
