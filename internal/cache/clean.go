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

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/storage"
)

// CleanOptions configures cache cleanup inside configured actr cache directories.
type CleanOptions struct {
	ConfigDir          string
	DryRun             bool
	Kind               string
	IncludeHostGoCache bool
	Hold               Hold // nil: the caller knows that no job runs
	HostGoEnv          func(name string) string
	RunHostGoClean     func(ctx context.Context) error
}

// CleanedTarget reports the outcome for a single cache target.
type CleanedTarget struct {
	Kind       string `json:"kind"`
	Path       string `json:"path"`
	FreedBytes int64  `json:"freed_bytes"`
	Deleted    bool   `json:"deleted"`
	DryRun     bool   `json:"dry_run,omitempty"`
}

// CleanReport summarizes a cache clean or dry-run execution.
type CleanReport struct {
	ConfigDir       string          `json:"config_dir"`
	CacheDir        string          `json:"cache_dir"`
	DryRun          bool            `json:"dry_run"`
	Targets         []CleanedTarget `json:"targets"`
	TotalFreedBytes int64           `json:"total_freed_bytes"`
	HostGoCleaned   bool            `json:"host_go_cleaned,omitempty"`
	HostGoBytes     int64           `json:"host_go_bytes,omitempty"`
}

type hostGoCache struct {
	path  string
	bytes int64
}

// Clean removes the caches of actr. It holds the daemon only to rename them and deletes them
// afterwards. What fails does not stop the rest: the report comes with the joined errors.
// The host Go build cache is only cleaned when IncludeHostGoCache is true and DryRun is false.
func Clean(ctx context.Context, opts CleanOptions) (*CleanReport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	kind := strings.TrimSpace(opts.Kind)
	if kind != "" && !slices.Contains(config.CacheKinds, kind) {
		return nil, fmt.Errorf("invalid cache kind %q; expected one of go-build, go-mod, npm, pnpm", opts.Kind)
	}
	cfgDir := opts.ConfigDir
	if cfgDir == "" {
		cfgDir = config.DefaultConfigDir()
	}
	loaded, err := config.LoadCacheConfig(cfgDir)
	if err != nil {
		return nil, err
	}

	report := &CleanReport{ConfigDir: cfgDir, CacheDir: loaded.Dir, DryRun: opts.DryRun, Targets: []CleanedTarget{}}
	kinds, errs := existingCaches(cfgDir, loaded.Dir, kind)
	var host *hostGoCache
	if opts.IncludeHostGoCache {
		host = measureHostGoCache(ctx, opts.HostGoEnv)
	}
	old := slices.DeleteFunc(leftovers(loaded.Dir), func(a setAside) bool { return kind != "" && a.kind != kind })

	if opts.DryRun {
		errs = append(errs, report.preview(old, kinds, host)...)
		return report, errors.Join(errs...)
	}
	removeErrs, err := report.remove(ctx, opts, old, kinds, host)
	if err != nil {
		return nil, err
	}
	return report, errors.Join(append(errs, removeErrs...)...)
}

// remove renames the caches under the hold, lets go, and then deletes them and the leftovers.
// The second result is the error of the hold: then nothing was touched.
func (r *CleanReport) remove(ctx context.Context, opts CleanOptions, old []setAside, kinds []string, host *hostGoCache) ([]error, error) {
	release, err := take(ctx, opts.Hold)
	if err != nil {
		return nil, err
	}
	renamed, errs := setAsideCaches(r.ConfigDir, r.CacheDir, kinds)
	// Go's own cache cannot be renamed away, so it is cleaned while no job can start.
	if host != nil {
		if err := r.cleanHostGo(ctx, *host, opts.RunHostGoClean); err != nil {
			errs = logged(errs, err)
		}
	}
	release()

	targets, removeErrs := removeSetAside(ctx, r.ConfigDir, r.CacheDir, append(old, renamed...))
	for _, t := range targets {
		r.Targets = append(r.Targets, t)
		r.TotalFreedBytes += t.FreedBytes
	}
	return append(errs, removeErrs...), nil
}

// existingCaches returns the kinds that have a cache folder that is safe to clean.
func existingCaches(cfgDir, cacheDir, only string) ([]string, []error) {
	var kinds []string
	var errs []error
	for _, kind := range config.CacheKinds {
		if only != "" && kind != only {
			continue
		}
		rel := filepath.Join("global", kind)
		if err := verifyTargetContainmentAndNoSymlinks(cfgDir, cacheDir, rel); err != nil {
			errs = logged(errs, err)
			continue
		}
		path := filepath.Join(cacheDir, rel)
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			errs = logged(errs, fmt.Errorf("stat cache target %q: %w", path, err))
			continue
		}
		kinds = append(kinds, kind)
	}
	return kinds, errs
}

// preview fills a dry run: sizes only.
func (r *CleanReport) preview(old []setAside, kinds []string, host *hostGoCache) []error {
	var errs []error
	add := func(kind, name string) {
		size, err := storage.MeasureDir(filepath.Join(globalDir(r.CacheDir), name))
		if err != nil {
			errs = logged(errs, fmt.Errorf("measure %s cache: %w", kind, err))
			return
		}
		path := filepath.Join(globalDir(r.CacheDir), kind)
		r.Targets = append(r.Targets, CleanedTarget{Kind: kind, Path: path, FreedBytes: size, DryRun: true})
		r.TotalFreedBytes += size
	}
	for _, aside := range old {
		add(aside.kind, aside.name)
	}
	for _, kind := range kinds {
		add(kind, kind)
	}
	if host != nil {
		r.HostGoBytes = host.bytes
		r.TotalFreedBytes += host.bytes
	}
	return errs
}

func measureHostGoCache(ctx context.Context, hostEnv func(string) string) *hostGoCache {
	path := resolveHostGoEnv(ctx, hostEnv, "GOCACHE")
	return &hostGoCache{path: path, bytes: measureIfPossible(path)}
}

// measureIfPossible counts an unknown or unreadable folder as nothing: the size is only a report.
func measureIfPossible(path string) int64 {
	if path == "" {
		return 0
	}
	size, err := storage.MeasureDir(path)
	if err != nil {
		return 0
	}
	return size
}

func (r *CleanReport) cleanHostGo(ctx context.Context, before hostGoCache, cleanFn func(context.Context) error) error {
	if cleanFn == nil {
		cleanFn = runDefaultHostGoClean
	}
	if err := cleanFn(ctx); err != nil {
		return fmt.Errorf("clean host go cache: %w", err)
	}
	r.HostGoCleaned = true
	r.HostGoBytes = before.bytes - min(before.bytes, measureIfPossible(before.path))
	r.TotalFreedBytes += r.HostGoBytes
	return nil
}
