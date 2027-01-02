//go:build !windows

package platform

import (
	"fmt"
	"syscall"
)

func availableDiskBytes(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, fmt.Errorf("statfs %q: %w", path, err)
	}
	if st.Bsize <= 0 {
		return 0, fmt.Errorf("invalid filesystem block size %d for %q", st.Bsize, path)
	}
	// Bavail and Bsize types differ across darwin/linux/android architectures.
	return uint64(st.Bavail) * uint64(st.Bsize), nil //nolint:unconvert
}
