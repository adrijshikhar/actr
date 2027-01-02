//go:build darwin

package platform

import (
	"errors"

	"golang.org/x/sys/unix"
)

func readProcessParents() (map[int32]int32, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	// ENOMEM: the list grew between the size query and the read.
	for retry := 0; retry < 3 && errors.Is(err, unix.ENOMEM); retry++ {
		procs, err = unix.SysctlKinfoProcSlice("kern.proc.all")
	}
	if err != nil {
		return nil, err
	}
	parents := make(map[int32]int32, len(procs))
	for i := range procs {
		parents[procs[i].Proc.P_pid] = procs[i].Eproc.Ppid
	}
	return parents, nil
}
