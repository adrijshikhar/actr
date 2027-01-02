//go:build !darwin && !linux && !windows

package platform

import "github.com/shirou/gopsutil/v4/process"

func readProcessParents() (map[int32]int32, error) {
	procs, err := process.Processes()
	if err != nil {
		return nil, err
	}
	parents := make(map[int32]int32, len(procs))
	for _, p := range procs {
		if ppid, err := p.Ppid(); err == nil {
			parents[p.Pid] = ppid
		}
	}
	return parents, nil
}
