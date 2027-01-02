package storage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"syscall"
	"time"

	"github.com/adrijshikhar/actr/internal/engine"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
)

// wsaeConnRefused is Windows' "connection refused"; no Unix has an error with this number.
const wsaeConnRefused = syscall.Errno(10061)

// runningJobs returns the running and queued jobs. No jobs and no error means that
// it is certain that none run.
func (m *Manager) runningJobs(ctx context.Context) ([]*monitor.JobInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	snap, err := m.opts.Snapshot(ctx)
	if err == nil {
		return snap.ActiveJobs, nil
	}
	stopped := errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, wsaeConnRefused)
	if stopped {
		held, lockErr := m.opts.DaemonLocked()
		if lockErr == nil && !held {
			return nil, nil
		}
		err = errors.Join(err, lockErr)
	}
	logger.Debug("storage: cannot tell which jobs run", "error", err)
	return nil, fmt.Errorf("%w: %w", web.ErrStorageDaemonUnknown, err)
}

// jobSuffix is what the folder name of a job ends with, such as "-3f2a9c1e".
func jobSuffix(jobID string) string {
	return strings.TrimPrefix(engine.JobDirName("x", jobID), "x")
}

// running matches the folders of running jobs.
type running struct {
	names    map[string]bool
	suffixes []string
}

// protect takes more folders than needed rather than fewer: any folder that ends
// like a running job's folder stays, whatever name the job has.
func protect(jobs []*monitor.JobInfo) running {
	r := running{names: map[string]bool{}}
	for _, job := range jobs {
		if job == nil {
			continue
		}
		for _, name := range []string{job.Name, "", "workspace"} {
			r.names[engine.JobDirName(name, job.ID)] = true
		}
		if suffix := jobSuffix(job.ID); suffix != "" {
			r.suffixes = append(r.suffixes, suffix)
		}
	}
	return r
}

func (r running) has(name string) bool {
	if r.names[name] {
		return true
	}
	for _, suffix := range r.suffixes {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}
