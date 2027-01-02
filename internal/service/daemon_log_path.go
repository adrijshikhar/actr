//go:build !android

package service

import "path/filepath"

// DaemonLogPath is the file that the service manager writes the daemon's output to.
func DaemonLogPath(configDir string) string {
	return filepath.Join(configDir, daemonLogFile)
}

// WebLogPath is the file that receives the output of the managed dashboard.
func WebLogPath(configDir string) string {
	return filepath.Join(configDir, "web.log")
}
