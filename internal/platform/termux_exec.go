package platform

import (
	"bytes"
	"context"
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
	maxShebangDepth     = 4
)

func shouldWrapTermuxExec(linker string) bool {
	if linker == "" {
		return false
	}
	info, err := os.Stat(linker)
	return err == nil && !info.IsDir()
}

type shebangFrame struct {
	arg    string
	script string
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

	resolved, ok := normalizeTermuxTarget(resolved, rewritePrefix)
	if !ok || !isTermuxPath(resolved, prefix) || !statExecutable(resolved) {
		return "", nil, "", false
	}

	origResolved := resolved
	current := resolved
	var frames []shebangFrame

	for depth := 0; depth <= maxShebangDepth; depth++ {
		header, ok := readExecHeader(current)
		if !ok {
			return "", nil, "", false
		}
		if isELFHeader(header) {
			if len(frames) == 0 {
				argv = make([]string, 0, 2+len(args))
				argv = append(argv, origResolved, origResolved)
				argv = append(argv, args...)
				return linker, argv, origResolved, true
			}
			argv = make([]string, 0, 2+len(frames)*2+len(args))
			argv = append(argv, origResolved, current)
			for i := len(frames) - 1; i >= 0; i-- {
				if frames[i].arg != "" {
					argv = append(argv, frames[i].arg)
				}
				argv = append(argv, frames[i].script)
			}
			argv = append(argv, args...)
			return linker, argv, current, true
		}

		if depth == maxShebangDepth {
			return "", nil, "", false
		}

		interpreter, interpreterArg, ok := parseShebangHeader(header)
		if !ok {
			return "", nil, "", false
		}
		interpreter, ok = normalizeTermuxTarget(interpreter, rewritePrefix)
		if !ok || !isTermuxPath(interpreter, prefix) || !statExecutable(interpreter) {
			return "", nil, "", false
		}

		frames = append(frames, shebangFrame{arg: interpreterArg, script: current})
		current = interpreter
	}

	return "", nil, "", false
}

func isAllowedTermuxPreload(key, value, prefix string) bool {
	if key != "LD_PRELOAD" || value == "" || prefix == "" {
		return false
	}
	if strings.ContainsAny(value, ": \t\r\n") || strings.Contains(value, "..") || strings.Contains(prefix, "..") {
		return false
	}
	if !filepath.IsAbs(prefix) || !filepath.IsAbs(value) {
		return false
	}
	cleanPrefix := filepath.Clean(prefix)
	if !HasPathPrefix(cleanPrefix, defaultTermuxRoot) {
		return false
	}
	if filepath.Clean(value) != value {
		return false
	}
	if filepath.Dir(value) != filepath.Join(cleanPrefix, "lib") {
		return false
	}
	base := filepath.Base(value)
	return base == "libtermux-exec.so" || (strings.HasPrefix(base, "libtermux-exec-") && strings.HasSuffix(base, ".so") && len(base) > len("libtermux-exec-.so"))
}

func androidBrowserCommand(
	ctx context.Context,
	rawURL string,
	lookPath func(string) (string, error),
	cmdFn func(context.Context, string, ...string) *exec.Cmd,
) (*exec.Cmd, error) {
	bin, err := lookPath("termux-open-url")
	if err != nil || bin == "" {
		return nil, ErrHeadlessEnvironment
	}
	return cmdFn(ctx, bin, rawURL), nil
}

func statExecutable(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

func normalizeTermuxTarget(p, rewritePrefix string) (string, bool) {
	p = rewriteTermuxBinPath(p, rewritePrefix)
	if !filepath.IsAbs(p) {
		abs, err := filepath.Abs(p)
		if err != nil {
			return "", false
		}
		p = abs
	}
	return p, true
}

func readExecHeader(p string) ([]byte, bool) {
	f, err := os.Open(p)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()

	var header [termuxHeaderMax]byte
	n, err := io.ReadFull(f, header[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, false
	}
	return header[:n], true
}

func isELFHeader(header []byte) bool {
	return len(header) >= 4 && header[0] == 0x7f && header[1] == 'E' && header[2] == 'L' && header[3] == 'F'
}

func parseShebangHeader(header []byte) (interpreter, arg string, ok bool) {
	if len(header) < 2 || header[0] != '#' || header[1] != '!' {
		return "", "", false
	}
	nlIdx := bytes.IndexByte(header, '\n')
	if nlIdx < 0 {
		return "", "", false
	}
	line := strings.TrimSpace(strings.TrimRight(string(header[2:nlIdx]), "\r"))
	if line == "" {
		return "", "", false
	}
	interpreter, arg = splitShebangLine(line)
	return interpreter, arg, interpreter != ""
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

func resolveRealPath(p string) (string, bool) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", false
	}
	realPath, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", false
	}
	return realPath, true
}

func isTermuxPath(p, prefix string) bool {
	realPath, ok := resolveRealPath(p)
	if !ok {
		return false
	}
	if prefix != "" {
		if realPrefix, ok := resolveRealPath(prefix); ok && HasPathPrefix(realPath, realPrefix) {
			return true
		}
	}
	if realRoot, ok := resolveRealPath(defaultTermuxRoot); ok && HasPathPrefix(realPath, realRoot) {
		return true
	}
	return false
}

func splitShebangLine(line string) (interpreter, arg string) {
	sepIdx := strings.IndexAny(line, " \t")
	if sepIdx < 0 {
		return line, ""
	}
	return line[:sepIdx], strings.TrimSpace(line[sepIdx+1:])
}
