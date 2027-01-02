//go:build android

package service

import (
	"os"
	"path/filepath"
)

// DaemonLogPath is the svlogd file of the runner service; the config directory plays no part here.
func DaemonLogPath(string) string {
	dir := resolveTermuxLogDir(os.Getenv("PREFIX"), TermuxRunnerServiceName)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, "current")
}
