//go:build android

package service

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/adrijshikhar/actr/internal/platform"
)

var termuxExec = platform.CommandContext

func currentTermuxSVBase() (string, error) {
	return resolveTermuxSVBase(os.Getenv("SVDIR"), os.Getenv("PREFIX"))
}

// Install creates the Termux runit service directory for actr-runner.
func Install(binPath string, configDirs ...string) error {
	resolvedBin, err := resolveBinPath(binPath)
	if err != nil {
		return err
	}
	svBase, err := currentTermuxSVBase()
	if err != nil {
		return err
	}
	script := GenerateTermuxRunnerRunScript(resolvedBin, resolveWorkDir(configDirs...))
	return termuxInstallService(svBase, os.Getenv("PREFIX"), TermuxRunnerServiceName, script)
}

// Status reports the runit status of actr-runner.
func Status() (string, error) {
	svBase, err := currentTermuxSVBase()
	if err != nil {
		return "", err
	}
	return termuxStatusService(svBase, termuxExec, TermuxRunnerServiceName)
}

// RunnerConfigDir is the config folder of the installed runner service, "" when unknown.
func RunnerConfigDir() string {
	svBase, err := currentTermuxSVBase()
	return configDirFromFile(filepath.Join(svBase, TermuxRunnerServiceName, "run"), err, termuxRunConfigDir)
}

// Start brings up actr-runner via runit sv.
func Start() error {
	svBase, err := currentTermuxSVBase()
	if err != nil {
		return err
	}
	return termuxStartService(svBase, termuxExec, TermuxRunnerServiceName)
}

// Stop stops actr-runner via runit sv.
func Stop() error {
	svBase, err := currentTermuxSVBase()
	if err != nil {
		return err
	}
	return termuxStopService(svBase, termuxExec, TermuxRunnerServiceName)
}

// Uninstall stops and removes the actr-runner runit service directory.
func Uninstall() error {
	svBase, err := currentTermuxSVBase()
	if err != nil {
		return err
	}
	return termuxUninstallService(svBase, termuxExec, TermuxRunnerServiceName)
}

// InstallWeb creates the Termux runit service directory for actr-web.
func InstallWeb(binPath, configDir string, noOpen bool) error {
	resolvedBin, err := resolveBinPath(binPath)
	if err != nil {
		return err
	}
	svBase, err := currentTermuxSVBase()
	if err != nil {
		return err
	}
	workDir := resolveWorkDir(configDir)
	script := GenerateTermuxWebRunScript(resolvedBin, workDir, noOpen)
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return fmt.Errorf("create web working directory: %w", err)
	}
	return termuxInstallService(svBase, os.Getenv("PREFIX"), TermuxWebServiceName, script)
}

// StatusWeb reports the runit status of actr-web.
func StatusWeb() (string, error) {
	svBase, err := currentTermuxSVBase()
	if err != nil {
		return "", err
	}
	return termuxStatusService(svBase, termuxExec, TermuxWebServiceName)
}

// StartWeb brings up actr-web via runit sv.
func StartWeb() error {
	svBase, err := currentTermuxSVBase()
	if err != nil {
		return err
	}
	return termuxStartService(svBase, termuxExec, TermuxWebServiceName)
}

// StopWeb stops actr-web via runit sv.
func StopWeb() error {
	svBase, err := currentTermuxSVBase()
	if err != nil {
		return err
	}
	return termuxStopService(svBase, termuxExec, TermuxWebServiceName)
}

// UninstallWeb stops and removes the actr-web runit service directory.
func UninstallWeb() error {
	svBase, err := currentTermuxSVBase()
	if err != nil {
		return err
	}
	return termuxUninstallService(svBase, termuxExec, TermuxWebServiceName)
}
