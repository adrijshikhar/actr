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
	CacheKindNPM     = "npm"
	CacheKindPNPM    = "pnpm"
)

// CacheKinds lists every supported cache kind.
var CacheKinds = []string{CacheKindGoBuild, CacheKindGoMod, CacheKindNPM, CacheKindPNPM}

const maxCacheAgeDays = 3650

// CacheYAMLConfig configures opt-in runner build/package cache isolation and limits.
type CacheYAMLConfig struct {
	Isolate    bool     `json:"isolate,omitempty" yaml:"isolate,omitempty"`
	Dir        string   `json:"dir,omitempty" yaml:"dir,omitempty"`
	MaxDiskMB  int64    `json:"max_disk_mb,omitempty" yaml:"max_disk_mb,omitempty"`
	MaxAgeDays int      `json:"max_age_days,omitempty" yaml:"max_age_days,omitempty"`
	MinFreeGB  int64    `json:"min_free_gb,omitempty" yaml:"min_free_gb,omitempty"`
	Include    []string `json:"include,omitempty" yaml:"include,omitempty"`
}

// ResolvedCacheConfig holds validated cache settings with defaults applied.
type ResolvedCacheConfig struct {
	Isolate    bool     `json:"isolate"`
	Dir        string   `json:"dir"`
	MaxDiskMB  int64    `json:"max_disk_mb"`
	MaxAgeDays int      `json:"max_age_days"`
	MinFreeGB  int64    `json:"min_free_gb"`
	Include    []string `json:"include"`
}

// HasKind reports whether the given cache kind is enabled in Include.
func (r ResolvedCacheConfig) HasKind(kind string) bool {
	return slices.Contains(r.Include, kind)
}

// KindDir returns the folder of one cache kind inside Dir.
func (r ResolvedCacheConfig) KindDir(kind string) string {
	return filepath.Join(r.Dir, "global", kind)
}

// HasLimit reports whether any clean-up limit is set.
func (r ResolvedCacheConfig) HasLimit() bool {
	return r.MaxDiskMB > 0 || r.MaxAgeDays > 0 || r.MinFreeGB > 0
}

// Validate checks cache config fields and validates dir containment relative to baseDir.
func (c CacheYAMLConfig) Validate(baseDir string) error {
	if _, err := resolveCacheDir(baseDir, c.Dir); err != nil {
		return err
	}
	if c.MaxDiskMB < 0 {
		return fmt.Errorf("cache max_disk_mb cannot be negative: %d", c.MaxDiskMB)
	}
	if c.MaxAgeDays < 0 {
		return fmt.Errorf("cache max_age_days cannot be negative: %d", c.MaxAgeDays)
	}
	if c.MaxAgeDays > maxCacheAgeDays {
		return fmt.Errorf("cache max_age_days cannot be above %d: %d", maxCacheAgeDays, c.MaxAgeDays)
	}
	if c.MinFreeGB < 0 {
		return fmt.Errorf("cache min_free_gb cannot be negative: %d", c.MinFreeGB)
	}
	for _, raw := range c.Include {
		if !slices.Contains(CacheKinds, strings.TrimSpace(raw)) {
			return fmt.Errorf("invalid cache include kind %q; expected one of %s", raw, strings.Join(CacheKinds, ", "))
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
	var include []string
	for _, raw := range c.Include {
		if kind := strings.TrimSpace(raw); !slices.Contains(include, kind) {
			include = append(include, kind)
		}
	}
	if len(include) == 0 {
		include = slices.Clone(CacheKinds)
	}
	return ResolvedCacheConfig{
		Isolate:    c.Isolate,
		Dir:        dir,
		MaxDiskMB:  c.MaxDiskMB,
		MaxAgeDays: c.MaxAgeDays,
		MinFreeGB:  c.MinFreeGB,
		Include:    include,
	}, nil
}

func resolveCacheDir(baseDir, value string) (string, error) {
	absBaseDir := ""
	if strings.TrimSpace(baseDir) != "" {
		abs, err := filepath.Abs(baseDir)
		if err != nil {
			return "", fmt.Errorf("resolve cache base dir: %w", err)
		}
		absBaseDir = abs
	}

	raw := strings.TrimSpace(value)
	if raw == "" {
		if absBaseDir == "" {
			return "_cache", nil
		}
		return filepath.Join(absBaseDir, "_cache"), nil
	}

	if strings.HasPrefix(raw, "~") {
		return "", fmt.Errorf("invalid cache dir %q: ~ is not expanded, write the full path", raw)
	}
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

// LoadCacheConfig reads the cache settings of the config file in cfgDir.
func LoadCacheConfig(cfgDir string) (ResolvedCacheConfig, error) {
	path, multiRepo, exists, err := retentionFile(cfgDir)
	if err != nil {
		return ResolvedCacheConfig{}, err
	}
	if !exists {
		return ResolveCacheConfig(cfgDir, CacheYAMLConfig{})
	}
	if multiRepo {
		supCfg, err := LoadSupervisorConfig(path)
		if err != nil {
			return ResolvedCacheConfig{}, err
		}
		return ResolveCacheConfig(supCfg.ConfigDir, supCfg.Global.Cache)
	}
	yamlCfg, err := LoadYAMLConfig(path)
	if errors.Is(err, os.ErrNotExist) {
		return ResolveCacheConfig(cfgDir, CacheYAMLConfig{})
	}
	if err != nil {
		return ResolvedCacheConfig{}, err
	}
	return ResolveCacheConfig(cfgDir, yamlCfg.Cache)
}
