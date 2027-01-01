// Package platform encapsulates OS-specific subprocess execution, host
// environment sanitization, browser launch, and runner metadata.
//
// Implementations are selected at compile time via Go build tags (keeping
// Android/Termux code out of desktop builds and separating linux && !android
// from android) while exposing small interfaces for callers and tests.
package platform

import (
	"context"
	"errors"
	"maps"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// ErrHeadlessEnvironment indicates no display server or URL handler is
// available to open a browser on the current host.
var ErrHeadlessEnvironment = errors.New("headless environment: no display server available")

// ExecEnv provides OS-safe subprocess creation and host environment layering.
type ExecEnv interface {
	CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd
	SanitizeHostEnv(environ []string) []string
	// ApplyCommandEnv replaces cmd.Env with baseEnv layered with extra while
	// preserving any OS-required trampoline metadata previously attached by
	// CommandContext (for example, TERMUX_EXEC__PROC_SELF_EXE on Android/Termux).
	ApplyCommandEnv(cmd *exec.Cmd, baseEnv []string, extra map[string]string)
}

// Metadata describes the host operating system and CPU architecture for GitHub
// Actions runner registration and diagnostics.
type Metadata interface {
	RunnerOS() string
	RunnerArch() string
	IsHeadless() bool
}

// BrowserOpener builds the OS command used to open an HTTP(S) URL.
type BrowserOpener interface {
	BrowserCommand(ctx context.Context, rawURL string) (*exec.Cmd, error)
}

// Platform groups the cohesive host OS capabilities provided by this package.
type Platform interface {
	ExecEnv
	Metadata
	BrowserOpener
}

// Current returns the compile-time Platform implementation for the host OS.
func Current() Platform {
	return defaultPlatform
}

// CommandContext returns an exec.Cmd configured for the host operating system.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	return defaultPlatform.CommandContext(ctx, name, args...)
}

// SanitizeHostEnv filters sensitive and injection-prone variables from environ.
func SanitizeHostEnv(environ []string) []string {
	return defaultPlatform.SanitizeHostEnv(environ)
}

// ApplyCommandEnv sets cmd.Env to baseEnv layered with extra while preserving
// any OS-required trampoline variables previously set by CommandContext.
func ApplyCommandEnv(cmd *exec.Cmd, baseEnv []string, extra map[string]string) {
	defaultPlatform.ApplyCommandEnv(cmd, baseEnv, extra)
}

// RunnerOS returns the GitHub Actions runner OS name for the current runtime.
func RunnerOS() string {
	return defaultPlatform.RunnerOS()
}

// RunnerArch returns the GitHub Actions runner architecture name for the current runtime.
func RunnerArch() string {
	return defaultPlatform.RunnerArch()
}

// IsHeadless reports whether the current host lacks a local desktop display server.
func IsHeadless() bool {
	return defaultPlatform.IsHeadless()
}

// BrowserCommand returns an exec.Cmd that opens rawURL in the system browser.
// It returns ErrHeadlessEnvironment when no display server or opener is present.
func BrowserCommand(ctx context.Context, rawURL string) (*exec.Cmd, error) {
	return defaultPlatform.BrowserCommand(ctx, rawURL)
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

func sanitizeHostEnv(environ []string, goos, prefix string) []string {
	sanitized := make([]string, 0, len(environ))
	for _, envVar := range environ {
		key, val, ok := strings.Cut(envVar, "=")
		if !ok || key == "" {
			continue
		}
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

func applyCommandEnv(cmd *exec.Cmd, baseEnv []string, extra map[string]string, preserveKeys ...string) {
	if cmd == nil {
		return
	}
	prevEnv := cmd.Env
	out := make([]string, len(baseEnv), len(baseEnv)+len(extra)+len(preserveKeys))
	copy(out, baseEnv)

	if len(extra) > 0 {
		keys := slices.Sorted(maps.Keys(extra))
		for _, k := range keys {
			out = SetEnvValue(out, k, extra[k])
		}
	}

	for _, key := range preserveKeys {
		out = preserveEnvKey(prevEnv, out, key)
	}
	cmd.Env = out
}

// SetEnvValue returns a copy of environ with key set to value, replacing any
// existing entry for key and dropping duplicate occurrences.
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

func preserveEnvKey(prevEnv, targetEnv []string, key string) []string {
	prefix := key + "="
	for _, entry := range prevEnv {
		if val, ok := strings.CutPrefix(entry, prefix); ok {
			return SetEnvValue(targetEnv, key, val)
		}
	}
	return targetEnv
}

// HasPathPrefix reports whether p equals prefix or lies beneath prefix on a
// path separator boundary.
func HasPathPrefix(p, prefix string) bool {
	cp := filepath.Clean(p)
	cpref := filepath.Clean(prefix)
	if cp == cpref {
		return true
	}
	sep := string(filepath.Separator)
	return strings.HasPrefix(cp, strings.TrimSuffix(cpref, sep)+sep)
}

func runnerOSFor(goos string) string {
	switch goos {
	case "darwin":
		return "macOS"
	case "linux":
		return "Linux"
	case "android":
		return "Android"
	case "windows":
		return "Windows"
	default:
		return goos
	}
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

type standardPlatform struct{}

func (standardPlatform) CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, name, args...)
}

func (standardPlatform) SanitizeHostEnv(environ []string) []string {
	return sanitizeHostEnv(environ, runtime.GOOS, "")
}

func (standardPlatform) ApplyCommandEnv(cmd *exec.Cmd, baseEnv []string, extra map[string]string) {
	applyCommandEnv(cmd, baseEnv, extra)
}

func (standardPlatform) RunnerOS() string {
	return runnerOSFor(runtime.GOOS)
}

func (standardPlatform) RunnerArch() string {
	return runnerArchFor(runtime.GOARCH)
}

func (standardPlatform) IsHeadless() bool {
	return false
}
