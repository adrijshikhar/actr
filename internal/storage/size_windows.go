package storage

import "io/fs"

type fileID struct{}

// diskUsage returns the file size.
// shortcut: counts sizes, not blocks, and a hard-linked file each time; add when Windows runs jobs.
func diskUsage(info fs.FileInfo) (int64, fileID, bool) {
	if info.IsDir() {
		return 0, fileID{}, false
	}
	return info.Size(), fileID{}, false
}
