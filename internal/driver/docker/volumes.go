package docker

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/adrijshikhar/actr/internal/driver"
)

// WithConfigDirs sets the folders that job volumes may not reach.
func (d *Driver) WithConfigDirs(dirs ...string) *Driver {
	d.configDirs = slices.DeleteFunc(slices.Clone(dirs), func(dir string) bool { return dir == "" })
	return d
}

func (d *Driver) checkVolumes(job *driver.JobContext) error {
	for _, volume := range job.Container.Volumes {
		if d.reachesConfigDir(volume, job) {
			return fmt.Errorf("volume %q reaches the actr config folder and is not allowed", volume)
		}
	}
	return nil
}

func (d *Driver) reachesConfigDir(volume string, job *driver.JobContext) bool {
	// The colon of a Windows drive letter does not end the source.
	drive := len(filepath.VolumeName(volume))
	end := strings.IndexByte(volume[drive:], ':')
	if end < 0 || !filepath.IsAbs(volume[:drive+end]) {
		return false
	}
	source, err := resolvePath(volume[:drive+end])
	if err != nil {
		return len(d.configDirs) > 0
	}
	// The job's own folders lie in the config folder and stay usable.
	for _, own := range []string{job.WorkspaceDir, job.TempDir} {
		if own != "" && liesIn(source, own) {
			return false
		}
	}
	for _, dir := range d.configDirs {
		resolved, err := resolvePath(dir)
		// The unresolved path counts too: its parents hold the link itself.
		if err != nil || liesIn(source, resolved) || liesIn(resolved, source) || liesIn(dir, source) {
			return true
		}
	}
	return false
}

// resolvePath resolves the links of the longest existing part of p.
func resolvePath(p string) (string, error) {
	p, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	rest := ""
	for {
		resolved, err := filepath.EvalSymlinks(p)
		if err == nil {
			return filepath.Join(resolved, rest), nil
		}
		// A link to a missing target exists itself, so its end is unknown.
		if _, lerr := os.Lstat(p); !errors.Is(err, fs.ErrNotExist) || lerr == nil || filepath.Dir(p) == p {
			return "", err
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = filepath.Dir(p)
	}
}

// liesIn reports whether p or one of its parents is the folder dir.
func liesIn(p, dir string) bool {
	want, err := os.Stat(dir)
	if err != nil {
		return false
	}
	p, err = filepath.Abs(p)
	if err != nil {
		return false
	}
	for {
		if got, err := os.Stat(p); err == nil && os.SameFile(got, want) {
			return true
		}
		parent := filepath.Dir(p)
		if parent == p {
			return false
		}
		p = parent
	}
}
