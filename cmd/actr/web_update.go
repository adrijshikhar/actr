package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/update"
	"github.com/adrijshikhar/actr/internal/web"
)

// newUpdateManager returns the manager and a function that replaces this process with the
// new program. The caller runs it after the server has stopped; it does nothing unless an update succeeded.
func newUpdateManager(ctx context.Context, cfgDir string, daemon *monitor.Client, stopWeb func()) (web.UpdateManager, func(token string) error) {
	// Resolved now: after the program file is replaced, Linux no longer names it.
	executable, err := os.Executable()
	if err == nil {
		executable, err = filepath.EvalSymlinks(executable)
	}
	if err != nil {
		logger.Error("update: cannot find this program, updates are off", "error", err)
		return nil, nil
	}
	cfg := update.Config{
		Version:     GetVersion(),
		Development: Commit == "none", // only release builds set the commit
		ConfigDir:   cfgDir,
		Executable:  executable,
		GOOS:        runtime.GOOS,
		GOARCH:      runtime.GOARCH,
		Service:     update.Service{Status: service.Status, Start: service.Start, Stop: service.Stop},
		Lock:        web.LockService,
		Run:         runUpdateCommand,
		StopWeb:     stopWeb,
	}
	if daemon != nil {
		cfg.Daemon = daemon
	}
	manager := update.New(ctx, cfg)
	manager.Background()
	return manager, func(token string) error {
		program, ok := manager.Result()
		if !ok {
			return nil
		}
		return execProgram(program, restartArgs(program, os.Args), restartEnv(os.Environ(), token))
	}
}

func runUpdateCommand(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	// A child of brew can keep the output open after brew itself is killed.
	cmd.WaitDelay = 10 * time.Second
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return append(out, exit.Stderr...), fmt.Errorf("run %s: %w", filepath.Base(name), err)
	}
	if err != nil {
		return out, fmt.Errorf("run %s: %w", filepath.Base(name), err)
	}
	return out, nil
}

// restartArgs keeps the arguments and stops the new program from opening a browser tab again.
func restartArgs(program string, args []string) []string {
	next := append([]string{program}, args[1:]...)
	if !slices.Contains(next, "--no-open") {
		next = append(next, "--no-open")
	}
	return next
}

// restartEnv hands the access token over in the environment, so that open pages stay signed in.
func restartEnv(environ []string, token string) []string {
	next := slices.DeleteFunc(slices.Clone(environ), func(entry string) bool {
		return strings.HasPrefix(entry, "ACTR_WEB_TOKEN=")
	})
	return append(next, "ACTR_WEB_TOKEN="+token)
}
