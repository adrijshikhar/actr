package cache

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/platform"
	"github.com/adrijshikhar/actr/internal/storage"
)

// pruneOrder is the order in which caches go for a size limit: the cheapest to rebuild first.
var pruneOrder = []string{config.CacheKindGoBuild, config.CacheKindNPM, config.CacheKindPNPM, config.CacheKindGoMod}

// PruneOptions configures automatic threshold-based cache and stale workspace pruning.
type PruneOptions struct {
	ConfigDir  string
	Hold       Hold // nil: the caller knows that no job runs
	Now        func() time.Time
	DiskFreeFn func(path string) (uint64, error)
}

// PruneReport summarizes an automatic Prune pass.
type PruneReport struct {
	Skipped         bool // no limit is set, or a job runs
	Targets         []CleanedTarget
	TotalFreedBytes int64
}

func (r *PruneReport) add(targets ...CleanedTarget) {
	for _, t := range targets {
		r.Targets = append(r.Targets, t)
		r.TotalFreedBytes += t.FreedBytes
	}
}

type measuredCache struct {
	kind   string
	bytes  int64
	newest time.Time
}

// Prune enforces max_disk_mb (down to 85 %), max_age_days and min_free_gb. It decides first, holds
// the daemon only to rename the caches, and deletes afterwards. What fails does not stop the rest:
// the report comes with the joined errors.
func Prune(ctx context.Context, opts PruneOptions) (*PruneReport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	cfgDir := opts.ConfigDir
	if cfgDir == "" {
		cfgDir = config.DefaultConfigDir()
	}
	loaded, err := config.LoadCacheConfig(cfgDir)
	if err != nil {
		return nil, err
	}

	report := &PruneReport{Targets: []CleanedTarget{}}
	targets, errs := removeSetAside(ctx, cfgDir, loaded.Dir, leftovers(loaded.Dir))
	report.add(targets...)
	if !loaded.HasLimit() {
		report.Skipped = true
		return report, errors.Join(errs...)
	}

	jobs, kinds, planErrs := plan(cfgDir, loaded, opts)
	errs = append(errs, planErrs...)
	if len(jobs) == 0 && len(kinds) == 0 {
		return report, errors.Join(errs...)
	}
	errs = append(errs, report.remove(ctx, cfgDir, loaded.Dir, opts.Hold, jobs, kinds)...)
	return report, errors.Join(errs...)
}

// plan measures what is there and decides what goes. It changes nothing.
func plan(cfgDir string, loaded config.ResolvedCacheConfig, opts PruneOptions) ([]storage.StaleWorkDir, []string, []error) {
	caches, errs := measureCaches(cfgDir, loaded.Dir, loaded.MaxAgeDays > 0)

	var jobs []storage.StaleWorkDir
	if loaded.MaxAgeDays > 0 || loaded.MinFreeGB > 0 {
		var err error
		// Running jobs are in this list too; they have ended once the hold succeeds.
		if jobs, err = storage.ListStaleWorkDirs(cfgDir, nil); err != nil {
			errs = logged(errs, fmt.Errorf("list stale work dirs: %w", err))
		}
	}

	var free uint64
	if loaded.MinFreeGB > 0 {
		diskFree := opts.DiskFreeFn
		if diskFree == nil {
			diskFree = platform.AvailableDiskBytes
		}
		var err error
		if free, err = diskFree(loaded.Dir); err != nil {
			// Without the free space nothing may go for this limit; the other limits still count.
			errs = logged(errs, fmt.Errorf("check available disk space for %q: %w", loaded.Dir, err))
			loaded.MinFreeGB = 0
		}
	}

	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}
	jobs, kinds := decide(loaded, jobs, caches, free, now())
	return jobs, kinds, errs
}

func measureCaches(cfgDir, cacheDir string, byAge bool) ([]measuredCache, []error) {
	var caches []measuredCache
	var errs []error
	for _, kind := range pruneOrder {
		rel := filepath.Join("global", kind)
		if err := verifyTargetContainmentAndNoSymlinks(cfgDir, cacheDir, rel); err != nil {
			errs = logged(errs, err)
			continue
		}
		path := filepath.Join(cacheDir, rel)
		info, err := os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = logged(errs, fmt.Errorf("stat cache target %q: %w", path, err))
			continue
		}
		size, err := storage.MeasureDir(path)
		if err != nil {
			errs = logged(errs, fmt.Errorf("measure cache target %q: %w", path, err))
			continue
		}
		c := measuredCache{kind: kind, bytes: size}
		if byAge {
			c.newest = newestFileTime(path, info.ModTime())
		}
		caches = append(caches, c)
	}
	return caches, errs
}

// decide picks what goes, without looking at any file. Caches come in pruneOrder. max_disk_mb counts
// and takes only caches; for min_free_gb the finished job folders go before the caches.
func decide(limits config.ResolvedCacheConfig, jobs []storage.StaleWorkDir, caches []measuredCache, free uint64, now time.Time) ([]storage.StaleWorkDir, []string) {
	jobs = slices.SortedFunc(slices.Values(jobs), func(a, b storage.StaleWorkDir) int {
		if c := a.ModTime.Compare(b.ModTime); c != 0 {
			return c
		}
		return strings.Compare(a.Rel, b.Rel)
	})
	s := &selection{jobs: jobs, caches: caches, goneJobs: make([]bool, len(jobs)), goneCaches: make([]bool, len(caches)), free: free}
	if limits.MaxAgeDays > 0 {
		s.olderThan(now.AddDate(0, 0, -limits.MaxAgeDays))
	}
	if limits.MaxDiskMB > 0 {
		s.shrinkCaches(limits.MaxDiskMB << 20)
	}
	s.freeUp(uint64(limits.MinFreeGB) << 30)
	return s.chosen()
}

// selection is what decide has picked so far; free counts what picking it frees.
type selection struct {
	jobs                 []storage.StaleWorkDir
	caches               []measuredCache
	goneJobs, goneCaches []bool
	free                 uint64
}

func (s *selection) takeJob(i int) {
	if !s.goneJobs[i] {
		s.goneJobs[i] = true
		s.free += uint64(s.jobs[i].Bytes)
	}
}

func (s *selection) takeCache(i int) {
	if !s.goneCaches[i] {
		s.goneCaches[i] = true
		s.free += uint64(s.caches[i].bytes)
	}
}

// olderThan takes old job folders, and go-build and npm when their newest file is old.
func (s *selection) olderThan(cutoff time.Time) {
	old := func(t time.Time) bool { return !t.IsZero() && t.Before(cutoff) }
	for i, job := range s.jobs {
		if old(job.ModTime) {
			s.takeJob(i)
		}
	}
	for i, c := range s.caches {
		if (c.kind == config.CacheKindGoBuild || c.kind == config.CacheKindNPM) && old(c.newest) {
			s.takeCache(i)
		}
	}
}

// shrinkCaches takes caches down to 85 % of limit, when all of them together were above it.
func (s *selection) shrinkCaches(limit int64) {
	var total, left int64
	for i, c := range s.caches {
		total += c.bytes
		if !s.goneCaches[i] {
			left += c.bytes
		}
	}
	if total <= limit {
		return
	}
	for i := 0; i < len(s.caches) && left > limit*85/100; i++ {
		if !s.goneCaches[i] {
			left -= s.caches[i].bytes
			s.takeCache(i)
		}
	}
}

func (s *selection) freeUp(minFree uint64) {
	for i := 0; i < len(s.jobs) && s.free < minFree; i++ {
		s.takeJob(i)
	}
	for i := 0; i < len(s.caches) && s.free < minFree; i++ {
		s.takeCache(i)
	}
}

func (s *selection) chosen() ([]storage.StaleWorkDir, []string) {
	var jobs []storage.StaleWorkDir
	var kinds []string
	for i, job := range s.jobs {
		if s.goneJobs[i] {
			jobs = append(jobs, job)
		}
	}
	for i, c := range s.caches {
		if s.goneCaches[i] {
			kinds = append(kinds, c.kind)
		}
	}
	return jobs, kinds
}

// remove renames the caches under the hold, lets go, and then deletes them and the job folders.
func (r *PruneReport) remove(ctx context.Context, cfgDir, cacheDir string, hold Hold, jobs []storage.StaleWorkDir, kinds []string) []error {
	release, err := take(ctx, hold)
	if errors.Is(err, ErrBusy) {
		r.Skipped = true
		return nil
	}
	if err != nil {
		return []error{fmt.Errorf("hold the daemon: %w", err)}
	}
	renamed, errs := setAsideCaches(cfgDir, cacheDir, kinds)
	release()

	// Job folders need no rename: their names are never used twice.
	for _, job := range jobs {
		if err := ctx.Err(); err != nil {
			return logged(errs, err)
		}
		target, err := removeJob(job)
		if err != nil {
			errs = logged(errs, err)
		}
		r.add(target)
	}
	targets, removeErrs := removeSetAside(ctx, cfgDir, cacheDir, renamed)
	r.add(targets...)
	return append(errs, removeErrs...)
}

// removeJob deletes the job folder first: without its _temp folder it would never be found again.
func removeJob(job storage.StaleWorkDir) (CleanedTarget, error) {
	path := filepath.Join(job.WorkFolder, job.Rel)
	freed, err := storage.SafeRemoveAll(job.WorkFolder, job.Rel)
	if err == nil && job.TempRel != "" {
		var temp int64
		temp, err = storage.SafeRemoveAll(job.WorkFolder, job.TempRel)
		freed += temp
	}
	if err != nil {
		err = fmt.Errorf("delete job folder %q: %w", path, err)
	}
	return CleanedTarget{Kind: "work", Path: path, FreedBytes: freed, Deleted: err == nil}, err
}

// newestFileTime is the time of the newest file below root, or fallback when there is none.
// Links are skipped.
func newestFileTime(root string, fallback time.Time) time.Time {
	var newest time.Time
	// The function never returns an error, so neither does WalkDir.
	_ = filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 {
			return nil //nolint:nilerr // unreadable or disappearing entry shouldn't abort pruning
		}
		if info, err := entry.Info(); err == nil && info.ModTime().After(newest) {
			newest = info.ModTime()
		}
		return nil
	})
	if newest.IsZero() {
		return fallback
	}
	return newest
}
