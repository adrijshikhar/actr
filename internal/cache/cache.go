// Package cache inspects and safely cleans opt-in isolated runner caches.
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
	"github.com/adrijshikhar/actr/internal/service"
	"github.com/adrijshikhar/actr/internal/storage"
)

// StatusOptions configures cache and storage status inspection.
type StatusOptions struct {
	ConfigDir     string
	LogPath       string
	HistoryDBPath string
	RunningJobs   []*monitor.JobInfo
	HostGoEnv     func(name string) string
}

// TargetStatus describes one configured or discovered runner cache directory.
type TargetStatus struct {
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	Exists   bool   `json:"exists"`
	Symlink  bool   `json:"symlink,omitempty"`
	Bytes    int64  `json:"bytes"`
	Isolated bool   `json:"isolated"`
}

// HostCacheHint reports read-only host Go cache usage when isolation is disabled.
type HostCacheHint struct {
	Kind   string `json:"kind"`
	EnvVar string `json:"env_var"`
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	Bytes  int64  `json:"bytes"`
}

// StatusReport summarizes actr runner caches, work dirs, logs, and optional host hints.
type StatusReport struct {
	ConfigDir       string          `json:"config_dir"`
	CacheDir        string          `json:"cache_dir"`
	Isolate         bool            `json:"isolate"`
	Targets         []TargetStatus  `json:"targets"`
	TotalCacheBytes int64           `json:"total_cache_bytes"`
	StaleWorkDirs   int             `json:"stale_work_dirs"`
	StaleWorkBytes  int64           `json:"stale_work_bytes"`
	DaemonLogPath   string          `json:"daemon_log_path"`
	DaemonLogBytes  int64           `json:"daemon_log_bytes"`
	HistoryDBPath   string          `json:"history_db_path"`
	HistoryDBBytes  int64           `json:"history_db_bytes"`
	HostHints       []HostCacheHint `json:"host_hints,omitempty"`
}

// CleanOptions configures cache cleanup inside configured actr cache directories.
type CleanOptions struct {
	ConfigDir          string
	DryRun             bool
	Kind               string
	IncludeHostGoCache bool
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

type cacheTargetSpec struct {
	kind     string
	rootDir  string
	rel      string
	isolated bool
}

// Status measures configured runner caches, stale _work dirs, daemon.log, history.db,
// and read-only host Go cache hints when isolation is off.
func Status(ctx context.Context, opts StatusOptions) (*StatusReport, error) {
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

	logPath := opts.LogPath
	if logPath == "" {
		logPath = service.DaemonLogPath(cfgDir)
	}
	historyDBPath := opts.HistoryDBPath
	if historyDBPath == "" {
		historyDBPath = filepath.Join(cfgDir, "history.db")
	}

	specs := collectTargetSpecs(loaded)
	targets := make([]TargetStatus, 0, len(specs))
	var totalBytes int64
	for _, spec := range specs {
		fullPath := filepath.Join(spec.rootDir, spec.rel)
		ts := TargetStatus{
			Kind:     spec.kind,
			Path:     fullPath,
			Isolated: spec.isolated,
		}
		info, lerr := os.Lstat(fullPath)
		switch {
		case errors.Is(lerr, fs.ErrNotExist):
		case lerr != nil:
			return nil, fmt.Errorf("stat cache path %q: %w", fullPath, lerr)
		case info.Mode()&os.ModeSymlink != 0:
			ts.Exists = true
			ts.Symlink = true
		default:
			ts.Exists = true
			b, merr := storage.MeasureDir(fullPath)
			if merr != nil {
				return nil, fmt.Errorf("measure cache path %q: %w", fullPath, merr)
			}
			ts.Bytes = b
			totalBytes += b
		}
		targets = append(targets, ts)
	}

	staleCount, staleBytes, err := storage.CountStaleWorkDirs(cfgDir, opts.RunningJobs)
	if err != nil {
		return nil, fmt.Errorf("count stale work dirs: %w", err)
	}
	logBytes, err := storage.MeasureFile(logPath)
	if err != nil {
		return nil, fmt.Errorf("measure daemon log: %w", err)
	}
	historyBytes, err := measureHistoryFiles(historyDBPath)
	if err != nil {
		return nil, fmt.Errorf("measure history db: %w", err)
	}

	report := &StatusReport{
		ConfigDir:       cfgDir,
		CacheDir:        loaded.Dir,
		Isolate:         loaded.Isolate,
		Targets:         targets,
		TotalCacheBytes: totalBytes,
		StaleWorkDirs:   staleCount,
		StaleWorkBytes:  staleBytes,
		DaemonLogPath:   logPath,
		DaemonLogBytes:  logBytes,
		HistoryDBPath:   historyDBPath,
		HistoryDBBytes:  historyBytes,
	}

	if !loaded.Isolate {
		report.HostHints = measureHostGoHints(ctx, opts.HostGoEnv)
	}

	return report, nil
}

// Clean removes configured actr runner caches within the configured cache roots.
// Host Go build cache is only cleaned via `go clean -cache` when IncludeHostGoCache is true and DryRun is false.
func Clean(ctx context.Context, opts CleanOptions) (*CleanReport, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	kindFilter := strings.TrimSpace(opts.Kind)
	if kindFilter != "" && !slices.Contains(config.CacheKinds, kindFilter) {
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

	specs := collectTargetSpecs(loaded)
	filtered := make([]cacheTargetSpec, 0, len(specs))
	for _, spec := range specs {
		if kindFilter != "" && spec.kind != kindFilter {
			continue
		}
		if err := verifyTargetContainmentAndNoSymlinks(cfgDir, spec.rootDir, spec.rel); err != nil {
			return nil, err
		}
		filtered = append(filtered, spec)
	}

	report := &CleanReport{
		ConfigDir: cfgDir,
		CacheDir:  loaded.Dir,
		DryRun:    opts.DryRun,
		Targets:   make([]CleanedTarget, 0, len(filtered)),
	}

	for _, spec := range filtered {
		fullPath := filepath.Join(spec.rootDir, spec.rel)
		if _, err := os.Lstat(fullPath); errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, fmt.Errorf("stat cache target %q: %w", fullPath, err)
		}

		if opts.DryRun {
			size, err := storage.MeasureDir(fullPath)
			if err != nil {
				return nil, fmt.Errorf("measure cache target %q: %w", fullPath, err)
			}
			report.Targets = append(report.Targets, CleanedTarget{
				Kind:       spec.kind,
				Path:       fullPath,
				FreedBytes: size,
				Deleted:    false,
				DryRun:     true,
			})
			report.TotalFreedBytes += size
			continue
		}

		freed, err := storage.SafeRemoveAll(spec.rootDir, spec.rel)
		if err != nil {
			return nil, fmt.Errorf("clean cache target %q: %w", fullPath, err)
		}
		report.Targets = append(report.Targets, CleanedTarget{
			Kind:       spec.kind,
			Path:       fullPath,
			FreedBytes: freed,
			Deleted:    true,
		})
		report.TotalFreedBytes += freed
	}

	if opts.IncludeHostGoCache {
		goCachePath := resolveHostGoEnv(ctx, opts.HostGoEnv, "GOCACHE")
		var before int64
		if goCachePath != "" {
			if b, err := storage.MeasureDir(goCachePath); err == nil {
				before = b
			}
		}
		if opts.DryRun {
			report.HostGoBytes = before
		} else {
			cleanFn := opts.RunHostGoClean
			if cleanFn == nil {
				cleanFn = runDefaultHostGoClean
			}
			if err := cleanFn(ctx); err != nil {
				return nil, fmt.Errorf("clean host go cache: %w", err)
			}
			var after int64
			if goCachePath != "" {
				if b, err := storage.MeasureDir(goCachePath); err == nil {
					after = b
				}
			}
			freed := before - min(before, after)
			report.HostGoCleaned = true
			report.HostGoBytes = freed
			report.TotalFreedBytes += freed
		}
	}

	return report, nil
}

func collectTargetSpecs(rc config.ResolvedCacheConfig) []cacheTargetSpec {
	specs := make([]cacheTargetSpec, 0, len(config.CacheKinds))
	for _, kind := range config.CacheKinds {
		specs = append(specs, cacheTargetSpec{
			kind:     kind,
			rootDir:  rc.Dir,
			rel:      filepath.Join("global", kind),
			isolated: rc.Isolate && rc.HasKind(kind),
		})
	}
	return specs
}

func verifyTargetContainmentAndNoSymlinks(cfgDir, rootDir, rel string) error {
	if rootDir == "" {
		return errors.New("cache root directory must not be empty")
	}
	absRoot, err := filepath.Abs(rootDir)
	if err != nil {
		return fmt.Errorf("resolve cache root %q: %w", rootDir, err)
	}
	if filepath.Dir(absRoot) == absRoot {
		return fmt.Errorf("refusing cache root at filesystem root %q", absRoot)
	}
	if absCfg, err := filepath.Abs(cfgDir); err == nil && absRoot == absCfg {
		return fmt.Errorf("refusing cache root equal to config directory %q", absCfg)
	}
	if home, err := os.UserHomeDir(); err == nil {
		if absHome, err := filepath.Abs(home); err == nil && absRoot == absHome {
			return fmt.Errorf("refusing cache root equal to home directory %q", absHome)
		}
	}

	if rootInfo, err := os.Lstat(absRoot); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("stat cache root %q: %w", absRoot, err)
		}
	} else if rootInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlink cache root %q", absRoot)
	}

	if rel == "" || rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("invalid relative cache path %q", rel)
	}

	cur := absRoot
	for _, seg := range strings.Split(filepath.Clean(rel), string(filepath.Separator)) {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return fmt.Errorf("cache path %q escapes cache root %q", rel, absRoot)
		}
		cur = filepath.Join(cur, seg)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return fmt.Errorf("stat cache path %q: %w", cur, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink inside cache path %q", cur)
		}
	}

	absTarget := filepath.Join(absRoot, rel)
	relCheck, err := filepath.Rel(absRoot, absTarget)
	if err != nil || relCheck == "." || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(filepath.Separator)) || filepath.IsAbs(relCheck) {
		return fmt.Errorf("cache path %q escapes cache root %q", absTarget, absRoot)
	}
	return nil
}

func measureHistoryFiles(dbPath string) (int64, error) {
	var total int64
	for _, p := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		b, err := storage.MeasureFile(p)
		if err != nil {
			return 0, err
		}
		total += b
	}
	return total, nil
}

func measureHostGoHints(ctx context.Context, hostEnv func(string) string) []HostCacheHint {
	var hints []HostCacheHint
	for _, item := range []struct {
		kind   string
		envVar string
	}{
		{config.CacheKindGoBuild, "GOCACHE"},
		{config.CacheKindGoMod, "GOMODCACHE"},
	} {
		path := resolveHostGoEnv(ctx, hostEnv, item.envVar)
		if path == "" {
			continue
		}
		hint := HostCacheHint{
			Kind:   item.kind,
			EnvVar: item.envVar,
			Path:   path,
		}
		if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink == 0 {
			hint.Exists = true
			if b, err := storage.MeasureDir(path); err == nil {
				hint.Bytes = b
			}
		}
		hints = append(hints, hint)
	}
	return hints
}

func resolveHostGoEnv(ctx context.Context, hostEnv func(string) string, name string) string {
	if hostEnv != nil {
		return strings.TrimSpace(hostEnv(name))
	}
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		return v
	}
	goBin, err := exec.LookPath("go")
	if err == nil {
		qCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		out, err := platform.CommandContext(qCtx, goBin, "env", name).Output()
		if err == nil {
			if val := strings.TrimSpace(string(out)); val != "" {
				return val
			}
		}
	}
	if name == "GOMODCACHE" {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, "go", "pkg", "mod")
		}
	}
	return ""
}

func runDefaultHostGoClean(ctx context.Context) error {
	goBin, err := exec.LookPath("go")
	if err != nil {
		return fmt.Errorf("find go binary: %w", err)
	}
	out, err := platform.CommandContext(ctx, goBin, "clean", "-cache").CombinedOutput()
	if err != nil {
		return fmt.Errorf("go clean -cache: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}
