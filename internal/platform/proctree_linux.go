//go:build linux

package platform

import (
	"bytes"
	"os"
	"strconv"
)

func readProcessParents() (map[int32]int32, error) {
	dir, err := os.Open("/proc")
	if err != nil {
		return nil, err
	}
	defer func() { _ = dir.Close() }()
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return nil, err
	}

	parents := make(map[int32]int32, len(names))
	for _, name := range names {
		pid, err := strconv.ParseInt(name, 10, 32)
		if err != nil {
			continue
		}
		// Exited processes, and on Android those of other users, cannot be read.
		stat, err := os.ReadFile("/proc/" + name + "/stat")
		if err != nil {
			continue
		}
		// The command name may contain spaces and ")"; state and ppid follow the last ")".
		fields := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
		if len(fields) < 2 {
			continue
		}
		ppid, err := strconv.ParseInt(string(fields[1]), 10, 32)
		if err != nil {
			continue
		}
		parents[int32(pid)] = int32(ppid)
	}
	return parents, nil
}
