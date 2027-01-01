//go:build android

package driver

import (
	"context"
	"os"
	"os/exec"
)

// CommandContext returns an exec.Cmd suitable for Android/Termux, routing Termux
// ELF binaries and shebang scripts through the system linker when required.
func CommandContext(ctx context.Context, name string, args ...string) *exec.Cmd {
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
