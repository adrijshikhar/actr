package driver

import (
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
