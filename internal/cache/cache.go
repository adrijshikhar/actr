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
	ConfigDir   string
	RunningJobs []*monitor.JobInfo
	HostGoEnv   func(name string) string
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

	logPath := service.DaemonLogPath(cfgDir)
	historyDBPath := filepath.Join(cfgDir, "history.db")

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
	var logBytes int64
	for _, path := range []string{logPath, storage.BackupLog(logPath)} {
		b, err := storage.MeasureFile(path)
		if err != nil {
			return nil, fmt.Errorf("measure daemon log: %w", err)
		}
		logBytes += b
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
