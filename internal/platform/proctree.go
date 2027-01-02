package platform

import "github.com/shirou/gopsutil/v4/process"

// listProcessParents maps every readable pid to its parent pid.
var listProcessParents = readProcessParents

// Descendants returns the children of pid, their children and so on, without pid itself.
// It returns nil if there are none or pid is gone.
func Descendants(pid int32) []*process.Process {
	if pid <= 0 {
		return nil
	}
	parents, err := listProcessParents()
	if err != nil {
		return nil
	}
	if _, ok := parents[pid]; !ok {
		return nil
	}
	children := make(map[int32][]int32, len(parents))
	for child, parent := range parents {
		children[parent] = append(children[parent], child)
	}

	seen := map[int32]bool{pid: true}
	var all []*process.Process
	for queue := []int32{pid}; len(queue) > 0; queue = queue[1:] {
		for _, child := range children[queue[0]] {
			if seen[child] {
				continue
			}
			seen[child] = true
			queue = append(queue, child)
			// Not process.NewProcess: it queries the system again for each pid.
			all = append(all, &process.Process{Pid: child})
		}
	}
	return all
}
