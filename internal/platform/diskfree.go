package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// AvailableDiskBytes returns the number of free bytes available to unprivileged callers
// on the filesystem containing path. If path does not yet exist, its nearest existing
// ancestor directory is queried.
func AvailableDiskBytes(path string) (uint64, error) {
	resolved, err := resolveExistingDiskPath(path)
	if err != nil {
		return 0, err
	}
	return availableDiskBytes(resolved)
}

func resolveExistingDiskPath(path string) (string, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", errors.New("path must not be empty")
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", path, err)
	}
	cur := abs
	for {
		_, err := os.Stat(cur)
		if err == nil {
			return cur, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("stat path %q: %w", cur, err)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return "", fmt.Errorf("no existing ancestor for %q: %w", path, err)
		}
		cur = parent
	}
}
