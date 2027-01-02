package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	CacheKindGoBuild = "go-build"
	CacheKindGoMod   = "go-mod"
	CacheKindCargo   = "cargo"
	CacheKindNPM     = "npm"
	CacheKindPNPM    = "pnpm"
)

// DefaultCacheIncludeKinds lists the cache kinds enabled by default when isolation is on.
var DefaultCacheIncludeKinds = []string{
	CacheKindGoBuild,
	CacheKindGoMod,
	CacheKindCargo,
	CacheKindNPM,
	CacheKindPNPM,
}

// ValidCacheKind reports whether kind is a supported cache kind.
func ValidCacheKind(kind string) bool {
	switch kind {
	case CacheKindGoBuild, CacheKindGoMod, CacheKindCargo, CacheKindNPM, CacheKindPNPM:
		return true
	default:
		return false
	}
}

// CacheYAMLConfig configures opt-in runner build/package cache isolation and limits.
// Pointer fields allow explicit false/0 per-repo overrides against global defaults.
type CacheYAMLConfig struct {
	Isolate     *bool    `json:"isolate,omitempty" yaml:"isolate,omitempty"`
	Dir         *string  `json:"dir,omitempty" yaml:"dir,omitempty"`
	MaxDiskMB   *int64   `json:"max_disk_mb,omitempty" yaml:"max_disk_mb,omitempty"`
	MaxAgeDays  *int     `json:"max_age_days,omitempty" yaml:"max_age_days,omitempty"`
	MinFreeGB   *int64   `json:"min_free_gb,omitempty" yaml:"min_free_gb,omitempty"`
	PruneOnIdle *bool    `json:"prune_on_idle,omitempty" yaml:"prune_on_idle,omitempty"`
	Include     []string `json:"include,omitempty" yaml:"include,omitempty"`
}

// ResolvedCacheConfig holds effective, validated cache settings after merging and defaults.
type ResolvedCacheConfig struct {
	Isolate     bool     `json:"isolate"`
	Dir         string   `json:"dir"`
	MaxDiskMB   int64    `json:"max_disk_mb"`
	MaxAgeDays  int      `json:"max_age_days"`
	MinFreeGB   int64    `json:"min_free_gb"`
	PruneOnIdle bool     `json:"prune_on_idle"`
	Include     []string `json:"include"`
}

// HasKind reports whether the given cache kind is enabled in Include.
func (r ResolvedCacheConfig) HasKind(kind string) bool {
	return slices.Contains(r.Include, kind)
}

// GoBuildDir returns the global Go build cache path inside Dir.
func (r ResolvedCacheConfig) GoBuildDir() string {
	return filepath.Join(r.Dir, "global", CacheKindGoBuild)
}

// GoModDir returns the global Go module cache path inside Dir.
func (r ResolvedCacheConfig) GoModDir() string {
	return filepath.Join(r.Dir, "global", CacheKindGoMod)
}

// CargoTargetDir returns the per-repo Cargo target directory path inside Dir.
func (r ResolvedCacheConfig) CargoTargetDir(alias string) string {
	return filepath.Join(r.Dir, "repos", alias, "cargo-target")
}

// NPMCacheDir returns the global npm cache directory path inside Dir.
func (r ResolvedCacheConfig) NPMCacheDir() string {
	return filepath.Join(r.Dir, "global", CacheKindNPM)
}

// PNPMStoreDir returns the global pnpm store directory path inside Dir.
func (r ResolvedCacheConfig) PNPMStoreDir() string {
	return filepath.Join(r.Dir, "global", "pnpm-store")
}

// MergeCacheYAMLConfig merges override onto base, preserving explicit false/0/empty values.
func MergeCacheYAMLConfig(base, override CacheYAMLConfig) CacheYAMLConfig {
	merged := CacheYAMLConfig{
		Isolate:     clonePtr(base.Isolate),
		Dir:         clonePtr(base.Dir),
		MaxDiskMB:   clonePtr(base.MaxDiskMB),
		MaxAgeDays:  clonePtr(base.MaxAgeDays),
		MinFreeGB:   clonePtr(base.MinFreeGB),
		PruneOnIdle: clonePtr(base.PruneOnIdle),
	}
	if base.Include != nil {
		merged.Include = slices.Clone(base.Include)
	}
	if override.Isolate != nil {
		merged.Isolate = clonePtr(override.Isolate)
	}
	if override.Dir != nil {
		merged.Dir = clonePtr(override.Dir)
	}
	if override.MaxDiskMB != nil {
		merged.MaxDiskMB = clonePtr(override.MaxDiskMB)
	}
	if override.MaxAgeDays != nil {
		merged.MaxAgeDays = clonePtr(override.MaxAgeDays)
	}
	if override.MinFreeGB != nil {
		merged.MinFreeGB = clonePtr(override.MinFreeGB)
	}
	if override.PruneOnIdle != nil {
		merged.PruneOnIdle = clonePtr(override.PruneOnIdle)
	}
	if override.Include != nil {
		merged.Include = slices.Clone(override.Include)
	}
	return merged
}

func clonePtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// Validate checks cache config fields and validates dir containment relative to baseDir.
func (c CacheYAMLConfig) Validate(baseDir string) error {
	_, err := resolveCacheDir(baseDir, c.Dir)
	if err != nil {
		return err
	}
	if c.MaxDiskMB != nil && *c.MaxDiskMB < 0 {
		return fmt.Errorf("cache max_disk_mb cannot be negative: %d", *c.MaxDiskMB)
	}
	if c.MaxAgeDays != nil && *c.MaxAgeDays < 0 {
		return fmt.Errorf("cache max_age_days cannot be negative: %d", *c.MaxAgeDays)
	}
	if c.MinFreeGB != nil && *c.MinFreeGB < 0 {
		return fmt.Errorf("cache min_free_gb cannot be negative: %d", *c.MinFreeGB)
	}
	for _, raw := range c.Include {
		kind := strings.TrimSpace(raw)
		if !ValidCacheKind(kind) {
			return fmt.Errorf("invalid cache include kind %q; expected one of go-build, go-mod, cargo, npm, pnpm", raw)
		}
	}
	return nil
}

// ResolveCacheConfig validates c against cfgDir and applies defaults.
func ResolveCacheConfig(cfgDir string, c CacheYAMLConfig) (ResolvedCacheConfig, error) {
	if err := c.Validate(cfgDir); err != nil {
		return ResolvedCacheConfig{}, err
	}
	dir, err := resolveCacheDir(cfgDir, c.Dir)
	if err != nil {
		return ResolvedCacheConfig{}, err
	}

	var out ResolvedCacheConfig
	out.Dir = dir
	if c.Isolate != nil {
		out.Isolate = *c.Isolate
	}
	if c.MaxDiskMB != nil {
		out.MaxDiskMB = *c.MaxDiskMB
	}
	if c.MaxAgeDays != nil {
		out.MaxAgeDays = *c.MaxAgeDays
	}
	if c.MinFreeGB != nil {
		out.MinFreeGB = *c.MinFreeGB
	}
	if c.PruneOnIdle != nil {
		out.PruneOnIdle = *c.PruneOnIdle
	}

	if c.Include != nil {
		seen := make(map[string]bool, len(c.Include))
		out.Include = make([]string, 0, len(c.Include))
		for _, raw := range c.Include {
			kind := strings.TrimSpace(raw)
			if !seen[kind] {
				seen[kind] = true
				out.Include = append(out.Include, kind)
			}
		}
	} else if out.Isolate {
		out.Include = slices.Clone(DefaultCacheIncludeKinds)
	}

	return out, nil
}

// ResolveRepoCacheConfig merges global and repo overrides and resolves defaults against cfgDir.
func ResolveRepoCacheConfig(cfgDir string, global, repo CacheYAMLConfig) (ResolvedCacheConfig, error) {
	return ResolveCacheConfig(cfgDir, MergeCacheYAMLConfig(global, repo))
}

func resolveCacheDir(baseDir string, rawPtr *string) (string, error) {
	absBaseDir := ""
	if strings.TrimSpace(baseDir) != "" {
		abs, err := filepath.Abs(baseDir)
		if err != nil {
			return "", fmt.Errorf("resolve cache base dir: %w", err)
		}
		absBaseDir = abs
	}

	if rawPtr == nil || strings.TrimSpace(*rawPtr) == "" {
		if absBaseDir == "" {
			return "_cache", nil
		}
		return filepath.Join(absBaseDir, "_cache"), nil
	}

	raw := strings.TrimSpace(*rawPtr)
	if strings.ContainsRune(raw, 0) {
		return "", fmt.Errorf("invalid cache dir %q: contains NUL byte", raw)
	}
	for _, seg := range splitPathComponents(raw) {
		if seg == ".." {
			return "", fmt.Errorf("invalid cache dir %q: path traversal is not allowed", raw)
		}
	}

	if !filepath.IsAbs(raw) {
		if absBaseDir == "" {
			return "", fmt.Errorf("relative cache dir %q requires a base config directory", raw)
		}
		candidate := absBaseDir + string(filepath.Separator) + raw
		if err := verifyCacheDirContained(absBaseDir, candidate); err != nil {
			return "", err
		}
		return filepath.Join(absBaseDir, raw), nil
	}

	cleaned := filepath.Clean(raw)
	if filepath.Dir(cleaned) == cleaned {
		return "", fmt.Errorf("invalid cache dir %q: cannot be filesystem root", raw)
	}
	if absBaseDir != "" && cleaned == absBaseDir {
		return "", fmt.Errorf("invalid cache dir %q: cannot equal config directory %q", raw, absBaseDir)
	}
	return cleaned, nil
}

func verifyCacheDirContained(absBaseDir, targetDir string) error {
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return fmt.Errorf("resolve cache dir: %w", err)
	}
	rel, err := filepath.Rel(absBaseDir, absTarget)
	if err != nil {
		return fmt.Errorf("cache dir containment check failed: %w", err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("cache dir %q escapes config base directory %q", targetDir, absBaseDir)
	}

	if evalBase, err := filepath.EvalSymlinks(absBaseDir); err == nil {
		evalTarget, err := evalSymlinksWithMissingLeaf(targetDir)
		if err != nil {
			return fmt.Errorf("cache dir containment check failed: %w", err)
		}
		symRel, err := filepath.Rel(evalBase, evalTarget)
		if err != nil || symRel == "." || symRel == ".." || strings.HasPrefix(symRel, ".."+string(filepath.Separator)) || filepath.IsAbs(symRel) {
			return fmt.Errorf("cache dir %q escapes config base directory %q", targetDir, absBaseDir)
		}
	}
	return nil
}

// RepoCacheEntry captures resolved cache settings and config dir for one repo.
type RepoCacheEntry struct {
	Alias     string
	ConfigDir string
	Cache     ResolvedCacheConfig
}

// LoadedCacheConfig describes the cache configuration loaded from cfgDir.
type LoadedCacheConfig struct {
	MultiRepo bool
	Global    ResolvedCacheConfig
	Repos     []RepoCacheEntry
}

// LoadCacheConfig reads single-repo or multi-repo cache configuration from cfgDir.
func LoadCacheConfig(cfgDir string) (LoadedCacheConfig, error) {
	path, multiRepo, exists, err := retentionFile(cfgDir)
	if err != nil {
		return LoadedCacheConfig{}, err
	}
	if !exists {
		global, err := ResolveCacheConfig(cfgDir, CacheYAMLConfig{})
		if err != nil {
			return LoadedCacheConfig{}, err
		}
		return LoadedCacheConfig{MultiRepo: false, Global: global}, nil
	}

	if multiRepo {
		supCfg, err := LoadSupervisorConfig(path)
		if err != nil {
			return LoadedCacheConfig{}, err
		}
		baseDir := supCfg.ConfigDir
		if baseDir == "" {
			baseDir = cfgDir
		}
		global, err := ResolveCacheConfig(baseDir, supCfg.Global.Cache)
		if err != nil {
			return LoadedCacheConfig{}, err
		}
		aliases := make([]string, 0, len(supCfg.Repos))
		for alias := range supCfg.Repos {
			aliases = append(aliases, alias)
		}
		slices.Sort(aliases)
		repos := make([]RepoCacheEntry, 0, len(aliases))
		for _, alias := range aliases {
			repo := supCfg.Repos[alias]
			rc, err := ResolveRepoCacheConfig(baseDir, supCfg.Global.Cache, repo.Cache)
			if err != nil {
				return LoadedCacheConfig{}, fmt.Errorf("repo %q: %w", alias, err)
			}
			repos = append(repos, RepoCacheEntry{
				Alias:     alias,
				ConfigDir: repo.ConfigDir,
				Cache:     rc,
			})
		}
		return LoadedCacheConfig{
			MultiRepo: true,
			Global:    global,
			Repos:     repos,
		}, nil
	}

	yamlCfg, err := LoadYAMLConfig(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return LoadedCacheConfig{}, err
	}
	var cacheYAML CacheYAMLConfig
	if yamlCfg != nil {
		cacheYAML = yamlCfg.Cache
	}
	global, err := ResolveCacheConfig(cfgDir, cacheYAML)
	if err != nil {
		return LoadedCacheConfig{}, err
	}
	return LoadedCacheConfig{
		MultiRepo: false,
		Global:    global,
	}, nil
}
