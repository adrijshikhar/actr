//go:build !windows

package storage

import (
	"io/fs"
	"syscall"
)

type fileID struct{ device, inode uint64 }

// diskUsage returns the space a file takes and whether other names share it.
func diskUsage(info fs.FileInfo) (int64, fileID, bool) {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size(), fileID{}, false
	}
	// The field types differ between systems.
	return int64(stat.Blocks) * 512, fileID{uint64(stat.Dev), uint64(stat.Ino)}, stat.Nlink > 1 //nolint:unconvert
}
