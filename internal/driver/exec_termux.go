package driver

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	defaultTermuxPrefix = "/data/data/com.termux/files/usr"
	defaultTermuxRoot   = "/data/data/com.termux"
	termuxLinker64      = "/system/bin/linker64"
	termuxSelfExeEnv    = "TERMUX_EXEC__PROC_SELF_EXE"
	termuxHeaderMax     = 256
)

func shouldWrapTermuxExec(linker string) bool {
	if linker == "" {
		return false
	}
	info, err := os.Stat(linker)
	return err == nil && !info.IsDir()
}

// wrapTermuxExec inspects an executable target and rewrites Termux-scoped ELF
// binaries and shebang scripts to invoke via the Android system linker.
func wrapTermuxExec(name string, args []string, prefix, linker string) (execPath string, argv []string, selfExe string, wrapped bool) {
	if name == "" || !shouldWrapTermuxExec(linker) {
		return "", nil, "", false
	}

	resolved := name
	if !strings.ContainsRune(name, '/') {
		lookedUp, err := exec.LookPath(name)
		if err != nil {
			return "", nil, "", false
		}
		resolved = lookedUp
	}

	rewritePrefix := prefix
	if rewritePrefix == "" {
		rewritePrefix = defaultTermuxPrefix
	}
	resolved = rewriteTermuxBinPath(resolved, rewritePrefix)

	if !isTermuxPath(resolved, prefix) {
		return "", nil, "", false
	}

	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
		return "", nil, "", false
	}

	f, err := os.Open(resolved)
	if err != nil {
		return "", nil, "", false
	}
	defer func() { _ = f.Close() }()

	var header [termuxHeaderMax]byte
	n, err := io.ReadFull(f, header[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", nil, "", false
	}

	if n >= 4 && header[0] == 0x7f && header[1] == 'E' && header[2] == 'L' && header[3] == 'F' {
		argv = make([]string, 0, 2+len(args))
		argv = append(argv, resolved, resolved)
		argv = append(argv, args...)
		return linker, argv, resolved, true
	}

	if n >= 2 && header[0] == '#' && header[1] == '!' {
		nlIdx := bytes.IndexByte(header[:n], '\n')
		if nlIdx < 0 {
			return "", nil, "", false
		}
		line := strings.TrimSpace(strings.TrimRight(string(header[2:nlIdx]), "\r"))
		if line == "" {
			return "", nil, "", false
		}
		interpreter, interpreterArg := splitShebangLine(line)
		interpreter = rewriteTermuxBinPath(interpreter, rewritePrefix)
		if !isTermuxPath(interpreter, prefix) {
			return "", nil, "", false
		}

		argv = make([]string, 0, 4+len(args))
		argv = append(argv, resolved, interpreter)
		if interpreterArg != "" {
			argv = append(argv, interpreterArg)
		}
		argv = append(argv, resolved)
		argv = append(argv, args...)
		return linker, argv, interpreter, true
	}

	return "", nil, "", false
}

func rewriteTermuxBinPath(p, prefix string) string {
	if prefix == "" {
		return p
	}
	cleanP := filepath.Clean(p)
	var suffix string
	switch {
	case strings.HasPrefix(cleanP, "/usr/bin/"):
		suffix = strings.TrimPrefix(cleanP, "/usr/bin/")
	case strings.HasPrefix(cleanP, "/bin/"):
		suffix = strings.TrimPrefix(cleanP, "/bin/")
	default:
		return p
	}
	if suffix == "" {
		return p
	}
	candidate := filepath.Join(prefix, "bin", suffix)
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return candidate
	}
	return p
}

func isTermuxPath(p, prefix string) bool {
	checkPath := p
	if abs, err := filepath.Abs(p); err == nil {
		checkPath = abs
	}
	if prefix != "" && HasPathPrefix(checkPath, prefix) {
		return true
	}
	return HasPathPrefix(checkPath, defaultTermuxRoot)
}

func splitShebangLine(line string) (interpreter, arg string) {
	sepIdx := strings.IndexAny(line, " \t")
	if sepIdx < 0 {
		return line, ""
	}
	return line[:sepIdx], strings.TrimSpace(line[sepIdx+1:])
}

// SetEnvValue returns a copy of environ with key set to value, replacing any
// existing entry for key.
func SetEnvValue(environ []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(environ)+1)
	replaced := false
	for _, entry := range environ {
		if strings.HasPrefix(entry, prefix) {
			if !replaced {
				out = append(out, prefix+value)
				replaced = true
			}
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, prefix+value)
	}
	return out
}

// PreserveTermuxExecEnv preserves TERMUX_EXEC__PROC_SELF_EXE from prevCmdEnv
// when a caller replaces cmd.Env after driver.CommandContext.
func PreserveTermuxExecEnv(prevCmdEnv, targetEnv []string) []string {
	prefix := termuxSelfExeEnv + "="
	for _, entry := range prevCmdEnv {
		if strings.HasPrefix(entry, prefix) {
			return SetEnvValue(targetEnv, termuxSelfExeEnv, strings.TrimPrefix(entry, prefix))
		}
	}
	return targetEnv
}
