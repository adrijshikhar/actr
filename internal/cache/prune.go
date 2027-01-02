package cache

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/platform"
	"github.com/adrijshikhar/actr/internal/storage"
)

// PruneOptions configures automatic threshold-based cache and stale workspace pruning.
type PruneOptions struct {
	ConfigDir    string
	RunningJobs  []*monitor.JobInfo
	DryRun       bool
	MaxDiskMB    int64
	MaxAgeDays   int
	MinFreeGB    int64
	Now          func() time.Time
	DiskFreeFn   func(path string) (uint64, error)
	RunPNPMPrune func(ctx context.Context, storeDir string) error
}

// PruneReport summarizes an automatic Prune pass.
type PruneReport struct {
	ConfigDir       string          `json:"config_dir"`
	CacheDir        string          `json:"cache_dir"`
	DryRun          bool            `json:"dry_run"`
	Skipped         bool            `json:"skipped,omitempty"`
	BeforeBytes     int64           `json:"before_bytes"`
	AfterBytes      int64           `json:"after_bytes"`
	TargetMaxBytes  int64           `json:"target_max_bytes,omitempty"`
	AvailableBefore uint64          `json:"available_before_bytes,omitempty"`
	AvailableAfter  uint64          `json:"available_after_bytes,omitempty"`
	Targets         []CleanedTarget `json:"targets"`
	TotalFreedBytes int64           `json:"total_freed_bytes"`
}

type measuredCacheTarget struct {
	spec       cacheTargetSpec
	fullPath   string
	bytes      int64
	newestTime time.Time
	maxAgeDays int
}

// Prune enforces configured max_disk_mb (with 85% hysteresis target), max_age_days,
// and min_free_gb thresholds in deterministic rebuild-cost order:
//  1. Stale completed _work/<job> directories
//  2. go-build
//  3. npm
//  4. pnpm (runs `pnpm store prune` first; full wipe only if still over threshold)
//  5. cargo (per-repo, oldest mtime first)
//  6. go-mod (last, full wipe only for space/free-disk thresholds)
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

	maxDiskMB := loaded.Global.MaxDiskMB
	if opts.MaxDiskMB > 0 {
		maxDiskMB = opts.MaxDiskMB
	}
	maxAgeDays := loaded.Global.MaxAgeDays
	if opts.MaxAgeDays > 0 {
		maxAgeDays = opts.MaxAgeDays
	}
	minFreeGB := loaded.Global.MinFreeGB
	if opts.MinFreeGB > 0 {
		minFreeGB = opts.MinFreeGB
	}

	repoMaxAge := make(map[string]int, len(loaded.Repos))
	anyRepoMaxAge := false
	for _, r := range loaded.Repos {
		age := r.Cache.MaxAgeDays
		if opts.MaxAgeDays > 0 {
			age = opts.MaxAgeDays
		}
		repoMaxAge[r.Alias] = age
		if age > 0 {
			anyRepoMaxAge = true
		}
	}

	report := &PruneReport{
		ConfigDir: cfgDir,
		CacheDir:  loaded.Global.Dir,
		DryRun:    opts.DryRun,
		Targets:   []CleanedTarget{},
	}

	if maxDiskMB <= 0 && maxAgeDays <= 0 && minFreeGB <= 0 && !anyRepoMaxAge {
		report.Skipped = true
		return report, nil
	}

	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()

	diskFreeFn := opts.DiskFreeFn
	if diskFreeFn == nil {
		diskFreeFn = platform.AvailableDiskBytes
	}

	specs := collectTargetSpecs(loaded, true)
	byKind := make(map[string][]measuredCacheTarget)
	var totalCacheBytes int64

	for _, spec := range specs {
		if err := verifyTargetContainmentAndNoSymlinks(cfgDir, spec.rootDir, spec.rel); err != nil {
			return nil, err
		}
		fullPath := filepath.Join(spec.rootDir, spec.rel)
		info, lerr := os.Lstat(fullPath)
		if errors.Is(lerr, fs.ErrNotExist) {
			continue
		}
		if lerr != nil {
			return nil, fmt.Errorf("stat cache target %q: %w", fullPath, lerr)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("refusing symlink inside cache path %q", fullPath)
		}

		sz, err := storage.MeasureDir(fullPath)
		if err != nil {
			return nil, fmt.Errorf("measure cache target %q: %w", fullPath, err)
		}
		newest, err := newestTreeModTime(fullPath, info.ModTime())
		if err != nil {
			return nil, fmt.Errorf("inspect mtime for %q: %w", fullPath, err)
		}
		ageLimit := maxAgeDays
		if spec.scope == "repo" && spec.repo != "" {
			if ra, ok := repoMaxAge[spec.repo]; ok {
				ageLimit = ra
			}
		}

		totalCacheBytes += sz
		byKind[spec.kind] = append(byKind[spec.kind], measuredCacheTarget{
			spec:       spec,
			fullPath:   fullPath,
			bytes:      sz,
			newestTime: newest,
			maxAgeDays: ageLimit,
		})
	}

	report.BeforeBytes = totalCacheBytes

	const mib = int64(1024 * 1024)
	const gib = uint64(1024 * 1024 * 1024)

	maxDiskBytes := maxDiskMB * mib
	targetMaxBytes := (maxDiskBytes * 85) / 100
	report.TargetMaxBytes = targetMaxBytes

	var minFreeBytes uint64
	if minFreeGB > 0 {
		minFreeBytes = uint64(minFreeGB) * gib
	}

	checkAvail := func() (uint64, error) {
		if minFreeBytes == 0 {
			return 0, nil
		}
		return diskFreeFn(loaded.Global.Dir)
	}

	availBefore, err := checkAvail()
	if err != nil {
		return nil, fmt.Errorf("check available disk space for %q: %w", loaded.Global.Dir, err)
	}
	report.AvailableBefore = availBefore
	report.AvailableAfter = availBefore

	needDiskPrune := maxDiskBytes > 0 && totalCacheBytes > maxDiskBytes
	needFreePrune := minFreeBytes > 0 && availBefore < minFreeBytes

	updateThresholds := func(freedCacheBytes int64) error {
		if freedCacheBytes > 0 {
			totalCacheBytes -= min(totalCacheBytes, freedCacheBytes)
		}
		if needDiskPrune && totalCacheBytes <= targetMaxBytes {
			needDiskPrune = false
		}
		if minFreeBytes > 0 {
			avail, err := checkAvail()
			if err != nil {
				return fmt.Errorf("re-check available disk space for %q: %w", loaded.Global.Dir, err)
			}
			report.AvailableAfter = avail
			needFreePrune = avail < minFreeBytes
		}
		return nil
	}

	// 1. Stale completed _work/<job> dirs (oldest first).
	staleWork, err := storage.ListStaleWorkDirs(cfgDir, opts.RunningJobs)
	if err != nil {
		return nil, fmt.Errorf("list stale work dirs: %w", err)
	}
	slices.SortFunc(staleWork, func(a, b storage.StaleWorkDir) int {
		if !a.ModTime.Equal(b.ModTime) {
			return a.ModTime.Compare(b.ModTime)
		}
		return strings.Compare(a.Rel, b.Rel)
	})
	for _, sw := range staleWork {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		expired := isAgeExpired(sw.ModTime, maxAgeDays, now)
		if !needDiskPrune && !needFreePrune && !expired {
			continue
		}
		fullPath := filepath.Join(sw.WorkFolder, sw.Rel)
		if opts.DryRun {
			report.Targets = append(report.Targets, CleanedTarget{
				Kind:       "work",
				Scope:      "work",
				Path:       fullPath,
				FreedBytes: sw.Bytes,
				Deleted:    false,
				DryRun:     true,
			})
			report.TotalFreedBytes += sw.Bytes
			continue
		}

		freed, err := storage.SafeRemoveAll(sw.WorkFolder, sw.Rel)
		if err != nil {
			return nil, fmt.Errorf("prune stale work dir %q: %w", fullPath, err)
		}
		if sw.TempRel != "" {
			tempFreed, terr := storage.SafeRemoveAll(sw.WorkFolder, sw.TempRel)
			if terr != nil {
				return nil, fmt.Errorf("prune stale work temp dir %q: %w", filepath.Join(sw.WorkFolder, sw.TempRel), terr)
			}
			freed += tempFreed
		}
		report.Targets = append(report.Targets, CleanedTarget{
			Kind:       "work",
			Scope:      "work",
			Path:       fullPath,
			FreedBytes: freed,
			Deleted:    true,
		})
		report.TotalFreedBytes += freed
		// Stale work dirs free disk space without changing _cache totalCacheBytes.
		if err := updateThresholds(0); err != nil {
			return nil, err
		}
	}

	removeCacheTarget := func(t measuredCacheTarget) error {
		if opts.DryRun {
			report.Targets = append(report.Targets, CleanedTarget{
				Kind:       t.spec.kind,
				Scope:      t.spec.scope,
				Repo:       t.spec.repo,
				Path:       t.fullPath,
				FreedBytes: t.bytes,
				Deleted:    false,
				DryRun:     true,
			})
			report.TotalFreedBytes += t.bytes
			totalCacheBytes -= min(totalCacheBytes, t.bytes)
			if needDiskPrune && totalCacheBytes <= targetMaxBytes {
				needDiskPrune = false
			}
			return nil
		}

		freed, err := storage.SafeRemoveAll(t.spec.rootDir, t.spec.rel)
		if err != nil {
			return fmt.Errorf("prune cache target %q: %w", t.fullPath, err)
		}
		report.Targets = append(report.Targets, CleanedTarget{
			Kind:       t.spec.kind,
			Scope:      t.spec.scope,
			Repo:       t.spec.repo,
			Path:       t.fullPath,
			FreedBytes: freed,
			Deleted:    true,
		})
		report.TotalFreedBytes += freed
		return updateThresholds(freed)
	}

	// 2. go-build (age-eligible and space-eligible).
	for _, t := range byKind[config.CacheKindGoBuild] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !needDiskPrune && !needFreePrune && !isAgeExpired(t.newestTime, t.maxAgeDays, now) {
			continue
		}
		if err := removeCacheTarget(t); err != nil {
			return nil, err
		}
	}

	// 3. npm (age-eligible and space-eligible).
	for _, t := range byKind[config.CacheKindNPM] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !needDiskPrune && !needFreePrune && !isAgeExpired(t.newestTime, t.maxAgeDays, now) {
			continue
		}
		if err := removeCacheTarget(t); err != nil {
			return nil, err
		}
	}

	// 4. pnpm (space-eligible only; never age-delete individual files).
	// Run `pnpm store prune` first when pnpm is available, then fall back to full store wipe only if still over threshold.
	for _, t := range byKind[config.CacheKindPNPM] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !needDiskPrune && !needFreePrune {
			break
		}
		if opts.DryRun {
			if err := removeCacheTarget(t); err != nil {
				return nil, err
			}
			continue
		}

		if err := runPNPMStorePruneIfAvailable(ctx, t.fullPath, opts.RunPNPMPrune); err == nil {
			afterPrune, merr := storage.MeasureDir(t.fullPath)
			if merr == nil {
				freedByStorePrune := t.bytes - min(t.bytes, afterPrune)
				t.bytes = afterPrune
				if freedByStorePrune > 0 {
					report.Targets = append(report.Targets, CleanedTarget{
						Kind:       t.spec.kind,
						Scope:      t.spec.scope,
						Repo:       t.spec.repo,
						Path:       t.fullPath,
						FreedBytes: freedByStorePrune,
						Deleted:    afterPrune == 0,
					})
					report.TotalFreedBytes += freedByStorePrune
					if err := updateThresholds(freedByStorePrune); err != nil {
						return nil, err
					}
				}
			}
		}

		if !needDiskPrune && !needFreePrune {
			break
		}
		if err := removeCacheTarget(t); err != nil {
			return nil, err
		}
	}

	// 5. cargo (per-repo, oldest mtime first; age-eligible and space-eligible).
	cargoTargets := slices.Clone(byKind[config.CacheKindCargo])
	slices.SortFunc(cargoTargets, func(a, b measuredCacheTarget) int {
		if !a.newestTime.Equal(b.newestTime) {
			return a.newestTime.Compare(b.newestTime)
		}
		if c := strings.Compare(a.spec.repo, b.spec.repo); c != 0 {
			return c
		}
		return strings.Compare(a.fullPath, b.fullPath)
	})
	for _, t := range cargoTargets {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !needDiskPrune && !needFreePrune && !isAgeExpired(t.newestTime, t.maxAgeDays, now) {
			continue
		}
		if err := removeCacheTarget(t); err != nil {
			return nil, err
		}
	}

	// 6. go-mod (last, space-eligible only; never age-delete individual files).
	for _, t := range byKind[config.CacheKindGoMod] {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !needDiskPrune && !needFreePrune {
			break
		}
		if err := removeCacheTarget(t); err != nil {
			return nil, err
		}
	}

	report.AfterBytes = totalCacheBytes
	return report, nil
}

func isAgeExpired(modTime time.Time, maxAgeDays int, now time.Time) bool {
	if maxAgeDays <= 0 || modTime.IsZero() {
		return false
	}
	cutoff := now.Add(-time.Duration(maxAgeDays) * 24 * time.Hour)
	return modTime.Before(cutoff)
}

func newestTreeModTime(root string, fallback time.Time) (time.Time, error) {
	newest := fallback
	hasFile := false
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // unreadable or disappearing entry shouldn't abort pruning
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink inside cache path %q", root)
		}
		if entry.IsDir() {
			return nil
		}
		info, ierr := entry.Info()
		if ierr != nil {
			return nil //nolint:nilerr // file may have vanished concurrently
		}
		if !hasFile || info.ModTime().After(newest) {
			newest = info.ModTime()
			hasFile = true
		}
		return nil
	})
	return newest, err
}

func runPNPMStorePruneIfAvailable(ctx context.Context, storeDir string, custom func(context.Context, string) error) error {
	if custom != nil {
		return custom(ctx, storeDir)
	}
	pnpmBin, err := exec.LookPath("pnpm")
	if err != nil {
		return err
	}
	qCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := platform.CommandContext(qCtx, pnpmBin, "store", "prune")
	platform.ApplyCommandEnv(cmd, platform.SanitizeHostEnv(os.Environ()), map[string]string{
		"PNPM_STORE_DIR": storeDir,
	})
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("pnpm store prune: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
