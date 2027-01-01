//go:build !darwin && !linux && !android

package service

import (
	"errors"
)

var errUnsupportedOS = errors.New("unsupported operating system for service management")

// Install returns an error on unsupported platforms.
func Install(binPath string, configDirs ...string) error {
	return errUnsupportedOS
}

// Status returns an error on unsupported platforms.
func Status() (string, error) {
	return "", errUnsupportedOS
}

// Start returns an error on unsupported platforms.
func Start() error {
	return errUnsupportedOS
}

// Stop returns an error on unsupported platforms.
func Stop() error {
	return errUnsupportedOS
}

// Uninstall returns an error on unsupported platforms.
func Uninstall() error {
	return errUnsupportedOS
}

// InstallWeb returns an error on unsupported platforms.
func InstallWeb(binPath, configDir string, opts WebOptions) error {
	return errUnsupportedOS
}

// StatusWeb returns an error on unsupported platforms.
func StatusWeb() (string, error) {
	return "", errUnsupportedOS
}

// StartWeb returns an error on unsupported platforms.
func StartWeb() error {
	return errUnsupportedOS
}

// StopWeb returns an error on unsupported platforms.
func StopWeb() error {
	return errUnsupportedOS
}

// UninstallWeb returns an error on unsupported platforms.
func UninstallWeb() error {
	return errUnsupportedOS
}
