//go:build android

package platform

import (
	"context"
	"os"
	"os/exec"
	"runtime"
)

type androidPlatform struct{}

var defaultPlatform Platform = androidPlatform{}

func (androidPlatform) CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
	if shouldWrapTermuxExec(termuxLinker64) {
		prefix := os.Getenv("PREFIX")
		if execPath, argv, selfExe, wrapped := wrapTermuxExec(name, args, prefix, termuxLinker64); wrapped {
			cmd := exec.CommandContext(ctx, execPath, argv[1:]...)
			cmd.Args[0] = argv[0]
			if selfExe != "" {
				cmd.Env = SetEnvValue(os.Environ(), termuxSelfExeEnv, selfExe)
			}
			return cmd
		}
	}
	return exec.CommandContext(ctx, name, args...)
}

func (androidPlatform) SanitizeHostEnv(environ []string) []string {
	return sanitizeHostEnv(environ, runtime.GOOS, os.Getenv("PREFIX"))
}

func (androidPlatform) ApplyCommandEnv(cmd *exec.Cmd, baseEnv []string, extra map[string]string) {
	applyCommandEnv(cmd, baseEnv, extra, termuxSelfExeEnv)
}

func (androidPlatform) RunnerOS() string {
	return runnerOSFor(runtime.GOOS)
}

func (androidPlatform) RunnerArch() string {
	return runnerArchFor(runtime.GOARCH)
}

func (androidPlatform) IsHeadless() bool {
	return true
}

func (p androidPlatform) BrowserCommand(ctx context.Context, rawURL string) (*exec.Cmd, error) {
	return androidBrowserCommand(ctx, rawURL, exec.LookPath, p.CommandContext)
}
