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
