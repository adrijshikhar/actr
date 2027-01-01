//go:build !darwin && !linux && !android

package service

// Install returns an error on unsupported platforms.
func Install(binPath string, configDirs ...string) error {
	return ErrUnsupportedOS
}

// Status returns an error on unsupported platforms.
func Status() (string, error) {
	return "", ErrUnsupportedOS
}

// Start returns an error on unsupported platforms.
func Start() error {
	return ErrUnsupportedOS
}

// Stop returns an error on unsupported platforms.
func Stop() error {
	return ErrUnsupportedOS
}

// Uninstall returns an error on unsupported platforms.
func Uninstall() error {
	return ErrUnsupportedOS
}

// InstallWeb returns an error on unsupported platforms.
func InstallWeb(binPath, configDir string, opts WebOptions) error {
	return ErrUnsupportedOS
}

// StatusWeb returns an error on unsupported platforms.
func StatusWeb() (string, error) {
	return "", ErrUnsupportedOS
}

// StartWeb returns an error on unsupported platforms.
func StartWeb() error {
	return ErrUnsupportedOS
}

// StopWeb returns an error on unsupported platforms.
func StopWeb() error {
	return ErrUnsupportedOS
}

// UninstallWeb returns an error on unsupported platforms.
func UninstallWeb() error {
	return ErrUnsupportedOS
}
