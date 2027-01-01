package driver

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/protocol"
)

type StepSpec struct {
	ID               string
	Name             string
	WorkingDirectory string
	Environment      map[string]string
	Script           string
	Shell            string
	OnProcessStart   func(pid int, pgid int)
}

type StepResult struct {
	ExitCode  int
	OOMKilled bool
	Error     error
}

type JobContext struct {
	JobID          string
	WorkflowName   string
	JobDisplayName string
	WorkspaceDir   string
	TempDir        string
	Container      *protocol.JobContainer
	Environment    map[string]string
	Limits         *config.LimitsConfig
}

type Driver interface {
	Name() string
	PrepareJob(ctx context.Context, job *JobContext) error
	ExecuteStep(ctx context.Context, step *StepSpec, stdout, stderr io.Writer) (*StepResult, error)
	CleanupJob(ctx context.Context) error
}

// Cloneable is an optional interface implemented by stateful drivers so each
// concurrent job receives an isolated instance.
type Cloneable interface {
	Clone() Driver
}

// SanitizeFileComponent replaces characters outside [a-zA-Z0-9_-] with '_' and
// caps length at 64 characters, returning fallback if the result is empty.
func SanitizeFileComponent(s, fallback string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
		if b.Len() >= 64 {
			break
		}
	}
	res := b.String()
	if res == "" {
		if fallback != "" {
			return fallback
		}
		return "item"
	}
	return res
}

// ShellArgs builds the command arguments for invoking scriptPath with shell.
// It passes "-e" only for POSIX shells that support it.
func ShellArgs(shell, scriptPath string) []string {
	if shell == "" {
		shell = "sh"
	}
	base := strings.ToLower(filepath.Base(strings.ReplaceAll(shell, "\\", "/")))
	switch base {
	case "sh", "bash", "dash", "ash", "zsh", "ksh":
		return []string{shell, "-e", scriptPath}
	default:
		return []string{shell, scriptPath}
	}
}

var blockedHostEnvPrefixes = []string{
	"AWS_",
	"LD_",
	"DYLD_",
	"AZURE_",
	"ACTR_",
	"GIT_CONFIG_",
}

var blockedHostEnvKeys = map[string]bool{
	"GITHUB_TOKEN":                   true,
	"GH_TOKEN":                       true,
	"SSH_AUTH_SOCK":                  true,
	"NODE_OPTIONS":                   true,
	"HOMEBREW_GITHUB_API_TOKEN":      true,
	"NPM_TOKEN":                      true,
	"DOCKER_AUTH_CONFIG":             true,
	"GOOGLE_APPLICATION_CREDENTIALS": true,
	"PYTHONPATH":                     true,
	"PYTHONSTARTUP":                  true,
	"BASH_ENV":                       true,
	"ENV":                            true,
	"IFS":                            true,
	"SHELLOPTS":                      true,
	"BASHOPTS":                       true,
	"GIT_SSH_COMMAND":                true,
	"GIT_ASKPASS":                    true,
	"GIT_EXEC_PATH":                  true,
	"RUBYOPT":                        true,
	"PERL5OPT":                       true,
	"JAVA_TOOL_OPTIONS":              true,
}

// IsBlockedHostEnv reports whether an environment variable key must be stripped
// from the inherited host environment before executing untrusted step or action code.
func IsBlockedHostEnv(key string) bool {
	upper := strings.ToUpper(strings.TrimSpace(key))
	for _, prefix := range blockedHostEnvPrefixes {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return blockedHostEnvKeys[upper]
}

// SanitizeHostEnvironment filters sensitive and injection-prone environment variables
// from the inherited host environment.
func SanitizeHostEnvironment(environ []string) []string {
	return sanitizeHostEnvironment(environ, runtime.GOOS, os.Getenv("PREFIX"))
}

func sanitizeHostEnvironment(environ []string, goos, prefix string) []string {
	sanitized := make([]string, 0, len(environ))
	for _, envVar := range environ {
		idx := strings.IndexByte(envVar, '=')
		if idx <= 0 {
			continue
		}
		key := envVar[:idx]
		val := envVar[idx+1:]
		if IsBlockedHostEnv(key) {
			if goos == "android" && isAllowedTermuxPreload(key, val, prefix) {
				sanitized = append(sanitized, envVar)
			}
			continue
		}
		sanitized = append(sanitized, envVar)
	}
	return sanitized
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

// RunnerOS returns the GitHub Actions runner OS name for the current runtime.
func RunnerOS() string {
	return runnerOSFor(runtime.GOOS)
}

func runnerOSFor(goos string) string {
	switch goos {
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	case "windows":
		return "Windows"
	default:
		return goos
	}
}

// RunnerArch returns the GitHub Actions runner architecture name for the current runtime.
func RunnerArch() string {
	return runnerArchFor(runtime.GOARCH)
}

func runnerArchFor(goarch string) string {
	switch goarch {
	case "arm64":
		return "ARM64"
	case "amd64":
		return "X64"
	case "386":
		return "X86"
	case "arm":
		return "ARM"
	default:
		return strings.ToUpper(goarch)
	}
}

// HasPathPrefix reports whether p is equal to prefix or lies beneath prefix on a path boundary.
func HasPathPrefix(p, prefix string) bool {
	cp := filepath.Clean(p)
	cpref := filepath.Clean(prefix)
	if cp == cpref {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(cp, strings.TrimSuffix(cpref, sep)+sep)
}
