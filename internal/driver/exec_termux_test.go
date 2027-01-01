package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeFakeFile(t *testing.T, path string, content []byte, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, content, mode))
}

func TestWrapTermuxExec_ELFInPrefix(t *testing.T) {
	tmp := t.TempDir()
	prefix := filepath.Join(tmp, "termux", "usr")
	linker := filepath.Join(tmp, "system", "bin", "linker64")
	writeFakeFile(t, linker, []byte("linker"), 0o755)

	gitBin := filepath.Join(prefix, "bin", "git")
	writeFakeFile(t, gitBin, []byte("\x7fELF\x02\x01\x01\x00"), 0o755)

	t.Setenv("PATH", filepath.Join(prefix, "bin"))

	execPath, argv, selfExe, wrapped := wrapTermuxExec("git", []string{"status", "--short"}, prefix, linker)
	require.True(t, wrapped)
	assert.Equal(t, linker, execPath)
	assert.Equal(t, []string{gitBin, gitBin, "status", "--short"}, argv)
	assert.Equal(t, gitBin, selfExe)
}

func TestWrapTermuxExec_ShebangWithoutArgAndUsrBinRewrite(t *testing.T) {
	tmp := t.TempDir()
	prefix := filepath.Join(tmp, "termux", "usr")
	linker := filepath.Join(tmp, "system", "bin", "linker64")
	writeFakeFile(t, linker, []byte("linker"), 0o755)

	shBin := filepath.Join(prefix, "bin", "sh")
	writeFakeFile(t, shBin, []byte("\x7fELF\x02\x01\x01\x00"), 0o755)

	script := filepath.Join(prefix, "bin", "myscript")
	writeFakeFile(t, script, []byte("#!/usr/bin/sh\necho hi\n"), 0o755)

	execPath, argv, selfExe, wrapped := wrapTermuxExec(script, []string{"-c", "echo ok"}, prefix, linker)
	require.True(t, wrapped)
	assert.Equal(t, linker, execPath)
	assert.Equal(t, []string{script, shBin, script, "-c", "echo ok"}, argv)
	assert.Equal(t, shBin, selfExe)

	// Direct /usr/bin/sh target rewrites to <prefix>/bin/sh ELF
	execPath, argv, selfExe, wrapped = wrapTermuxExec("/usr/bin/sh", []string{"-e", "run.sh"}, prefix, linker)
	require.True(t, wrapped)
	assert.Equal(t, linker, execPath)
	assert.Equal(t, []string{shBin, shBin, "-e", "run.sh"}, argv)
	assert.Equal(t, shBin, selfExe)
}

func TestWrapTermuxExec_ShebangWithArgAndCRLF(t *testing.T) {
	tmp := t.TempDir()
	prefix := filepath.Join(tmp, "termux", "usr")
	linker := filepath.Join(tmp, "system", "bin", "linker64")
	writeFakeFile(t, linker, []byte("linker"), 0o755)

	envBin := filepath.Join(prefix, "bin", "env")
	writeFakeFile(t, envBin, []byte("\x7fELF\x02\x01\x01\x00"), 0o755)

	script := filepath.Join(prefix, "tmp", "step.sh")
	writeFakeFile(t, script, []byte("#! \t/usr/bin/env \t bash \r\necho hello\r\n"), 0o755)

	execPath, argv, selfExe, wrapped := wrapTermuxExec(script, []string{"arg1"}, prefix, linker)
	require.True(t, wrapped)
	assert.Equal(t, linker, execPath)
	assert.Equal(t, []string{script, envBin, "bash", script, "arg1"}, argv)
	assert.Equal(t, envBin, selfExe)
}

func TestWrapTermuxExec_OutsidePrefixUnwrapped(t *testing.T) {
	tmp := t.TempDir()
	prefix := filepath.Join(tmp, "termux", "usr")
	linker := filepath.Join(tmp, "system", "bin", "linker64")
	writeFakeFile(t, linker, []byte("linker"), 0o755)

	outsideELF := filepath.Join(tmp, "outside", "bin", "tool")
	writeFakeFile(t, outsideELF, []byte("\x7fELF\x02\x01\x01\x00"), 0o755)

	_, _, _, wrapped := wrapTermuxExec(outsideELF, nil, prefix, linker)
	assert.False(t, wrapped)

	// Script inside prefix whose shebang interpreter is outside prefix (e.g. /system/bin/sh)
	sysScript := filepath.Join(prefix, "bin", "sys.sh")
	writeFakeFile(t, sysScript, []byte("#!/system/bin/sh\necho ok\n"), 0o755)
	_, _, _, wrapped = wrapTermuxExec(sysScript, nil, prefix, linker)
	assert.False(t, wrapped)
}

func TestWrapTermuxExec_UnwrappedCases(t *testing.T) {
	tmp := t.TempDir()
	prefix := filepath.Join(tmp, "termux", "usr")
	linker := filepath.Join(tmp, "system", "bin", "linker64")

	elfInPrefix := filepath.Join(prefix, "bin", "tool")
	writeFakeFile(t, elfInPrefix, []byte("\x7fELF\x02\x01\x01\x00"), 0o755)

	// Missing linker
	_, _, _, wrapped := wrapTermuxExec(elfInPrefix, nil, prefix, linker)
	assert.False(t, wrapped)

	// Create linker for remaining checks
	writeFakeFile(t, linker, []byte("linker"), 0o755)

	// Non-executable file inside prefix
	nonExec := filepath.Join(prefix, "bin", "nonexec")
	writeFakeFile(t, nonExec, []byte("\x7fELF\x02\x01\x01\x00"), 0o644)
	_, _, _, wrapped = wrapTermuxExec(nonExec, nil, prefix, linker)
	assert.False(t, wrapped)

	// Plain text file without ELF or #! header
	plain := filepath.Join(prefix, "bin", "plain")
	writeFakeFile(t, plain, []byte("echo hello\n"), 0o755)
	_, _, _, wrapped = wrapTermuxExec(plain, nil, prefix, linker)
	assert.False(t, wrapped)

	// Shebang line exceeding 256 bytes without newline
	longShebang := filepath.Join(prefix, "bin", "long")
	writeFakeFile(t, longShebang, []byte("#!"+strings.Repeat("a", 300)), 0o755)
	_, _, _, wrapped = wrapTermuxExec(longShebang, nil, prefix, linker)
	assert.False(t, wrapped)

	// Command not found in PATH
	t.Setenv("PATH", filepath.Join(prefix, "bin"))
	_, _, _, wrapped = wrapTermuxExec("definitely-missing-binary", nil, prefix, linker)
	assert.False(t, wrapped)
}

func TestWrapTermuxExec_ShebangInterpreterValidation(t *testing.T) {
	tmp := t.TempDir()
	prefix := filepath.Join(tmp, "termux", "usr")
	linker := filepath.Join(tmp, "system", "bin", "linker64")
	writeFakeFile(t, linker, []byte("linker"), 0o755)

	// Shebang pointing to a non-executable Termux file -> unwrapped
	nonExecInterp := filepath.Join(prefix, "bin", "nonexec-sh")
	writeFakeFile(t, nonExecInterp, []byte("\x7fELF\x02\x01\x01\x00"), 0o644)
	scriptNonExec := filepath.Join(prefix, "bin", "call-nonexec")
	writeFakeFile(t, scriptNonExec, []byte("#!"+nonExecInterp+"\necho hi\n"), 0o755)
	_, _, _, wrapped := wrapTermuxExec(scriptNonExec, nil, prefix, linker)
	assert.False(t, wrapped)

	// Shebang pointing to a non-ELF / plain-text executable Termux file -> unwrapped
	plainInterp := filepath.Join(prefix, "bin", "plain-sh")
	writeFakeFile(t, plainInterp, []byte("echo not elf or shebang\n"), 0o755)
	scriptPlain := filepath.Join(prefix, "bin", "call-plain")
	writeFakeFile(t, scriptPlain, []byte("#!"+plainInterp+"\necho hi\n"), 0o755)
	_, _, _, wrapped = wrapTermuxExec(scriptPlain, nil, prefix, linker)
	assert.False(t, wrapped)

	// Shebang pointing to a missing Termux interpreter -> unwrapped
	missingInterp := filepath.Join(prefix, "bin", "missing-sh")
	scriptMissing := filepath.Join(prefix, "bin", "call-missing")
	writeFakeFile(t, scriptMissing, []byte("#!"+missingInterp+"\necho hi\n"), 0o755)
	_, _, _, wrapped = wrapTermuxExec(scriptMissing, nil, prefix, linker)
	assert.False(t, wrapped)
}

func TestWrapTermuxExec_NestedShebangAndDepthLimit(t *testing.T) {
	tmp := t.TempDir()
	prefix := filepath.Join(tmp, "termux", "usr")
	linker := filepath.Join(tmp, "system", "bin", "linker64")
	writeFakeFile(t, linker, []byte("linker"), 0o755)

	elfInterp := filepath.Join(prefix, "bin", "elf-interp")
	writeFakeFile(t, elfInterp, []byte("\x7fELF\x02\x01\x01\x00"), 0o755)

	// Nested shebang: scriptA -> scriptB -> elfInterp
	scriptB := filepath.Join(prefix, "bin", "scriptB")
	writeFakeFile(t, scriptB, []byte("#!"+elfInterp+" argB\necho B\n"), 0o755)

	scriptA := filepath.Join(prefix, "bin", "scriptA")
	writeFakeFile(t, scriptA, []byte("#!"+scriptB+" argA\necho A\n"), 0o755)

	execPath, argv, selfExe, wrapped := wrapTermuxExec(scriptA, []string{"user1", "user2"}, prefix, linker)
	require.True(t, wrapped)
	assert.Equal(t, linker, execPath)
	assert.Equal(t, []string{scriptA, elfInterp, "argB", scriptB, "argA", scriptA, "user1", "user2"}, argv)
	assert.Equal(t, elfInterp, selfExe)

	// Deep nested shebang (> maxShebangDepth) -> unwrapped
	prev := elfInterp
	for i := 1; i <= maxShebangDepth+1; i++ {
		next := filepath.Join(prefix, "bin", "chain-"+string(rune('0'+i)))
		writeFakeFile(t, next, []byte("#!"+prev+"\n"), 0o755)
		prev = next
	}
	_, _, _, wrapped = wrapTermuxExec(prev, nil, prefix, linker)
	assert.False(t, wrapped)
}

func TestWrapTermuxExec_SymlinkHandling(t *testing.T) {
	tmp := t.TempDir()
	prefix := filepath.Join(tmp, "termux", "usr")
	linker := filepath.Join(tmp, "system", "bin", "linker64")
	writeFakeFile(t, linker, []byte("linker"), 0o755)

	// Symlink inside Termux prefix pointing outside -> rejected
	outsideELF := filepath.Join(tmp, "outside", "bin", "evil")
	writeFakeFile(t, outsideELF, []byte("\x7fELF\x02\x01\x01\x00"), 0o755)
	escapeLink := filepath.Join(prefix, "bin", "escape")
	require.NoError(t, os.MkdirAll(filepath.Dir(escapeLink), 0o755))
	require.NoError(t, os.Symlink(outsideELF, escapeLink))

	_, _, _, wrapped := wrapTermuxExec(escapeLink, nil, prefix, linker)
	assert.False(t, wrapped)

	// Shebang pointing to symlink inside prefix that points outside -> rejected
	scriptViaEscape := filepath.Join(prefix, "bin", "via-escape")
	writeFakeFile(t, scriptViaEscape, []byte("#!"+escapeLink+"\necho hi\n"), 0o755)
	_, _, _, wrapped = wrapTermuxExec(scriptViaEscape, nil, prefix, linker)
	assert.False(t, wrapped)

	// Dangling symlink inside Termux prefix -> rejected
	danglingLink := filepath.Join(prefix, "bin", "dangling")
	require.NoError(t, os.Symlink(filepath.Join(prefix, "bin", "nonexistent"), danglingLink))
	_, _, _, wrapped = wrapTermuxExec(danglingLink, nil, prefix, linker)
	assert.False(t, wrapped)

	// Multicall symlink inside Termux prefix pointing to Termux ELF -> wrapped, preserves invoked path
	busybox := filepath.Join(prefix, "bin", "busybox")
	writeFakeFile(t, busybox, []byte("\x7fELF\x02\x01\x01\x00"), 0o755)
	egrepLink := filepath.Join(prefix, "bin", "egrep")
	require.NoError(t, os.Symlink(busybox, egrepLink))

	execPath, argv, selfExe, wrapped := wrapTermuxExec(egrepLink, []string{"pat"}, prefix, linker)
	require.True(t, wrapped)
	assert.Equal(t, linker, execPath)
	assert.Equal(t, []string{egrepLink, egrepLink, "pat"}, argv)
	assert.Equal(t, egrepLink, selfExe)
}

func TestWrapTermuxExec_RelativePathNormalizedToAbs(t *testing.T) {
	tmp := t.TempDir()
	prefix := filepath.Join(tmp, "termux", "usr")
	linker := filepath.Join(tmp, "system", "bin", "linker64")
	writeFakeFile(t, linker, []byte("linker"), 0o755)

	tool := filepath.Join(prefix, "bin", "tool")
	writeFakeFile(t, tool, []byte("\x7fELF\x02\x01\x01\x00"), 0o755)

	t.Chdir(prefix)
	absTool, err := filepath.Abs("./bin/tool")
	require.NoError(t, err)

	execPath, argv, selfExe, wrapped := wrapTermuxExec("./bin/tool", []string{"--flag"}, prefix, linker)
	require.True(t, wrapped)
	assert.Equal(t, linker, execPath)
	assert.True(t, filepath.IsAbs(argv[0]))
	assert.Equal(t, []string{absTool, absTool, "--flag"}, argv)
	assert.Equal(t, absTool, selfExe)
}

func TestPreserveTermuxExecEnv(t *testing.T) {
	base := []string{"PATH=/bin", "TERMUX_EXEC__PROC_SELF_EXE=/old/actr", "SAFE=1"}
	prev := []string{"PATH=/bin", "TERMUX_EXEC__PROC_SELF_EXE=/data/data/com.termux/files/usr/bin/sh"}

	got := PreserveTermuxExecEnv(prev, base)
	assert.Equal(t, []string{
		"PATH=/bin",
		"TERMUX_EXEC__PROC_SELF_EXE=/data/data/com.termux/files/usr/bin/sh",
		"SAFE=1",
	}, got)

	assert.Equal(t, base, PreserveTermuxExecEnv(nil, base))
}
