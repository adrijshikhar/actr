package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var repoAliasRegexp = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// ValidateRepoAlias ensures a repository alias is a safe single path-component identifier.
func ValidateRepoAlias(alias string) error {
	if alias == "" {
		return fmt.Errorf("repo alias must not be empty")
	}
	if strings.Contains(alias, "..") || strings.ContainsAny(alias, `/\`) {
		return fmt.Errorf("invalid repo alias %q: path traversal characters are not allowed", alias)
	}
	if !repoAliasRegexp.MatchString(alias) {
		return fmt.Errorf("invalid repo alias %q: must match ^[a-zA-Z0-9][a-zA-Z0-9._-]*$", alias)
	}
	return nil
}

// evalSymlinksWithMissingLeaf resolves symlinks for target. When target (or trailing
// components) do not exist, it resolves the nearest existing ancestor (and follows
// any dangling symlinks encountered) so containment checks cannot be bypassed by
// non-existent leaf directories or dangling symlinks.
func evalSymlinksWithMissingLeaf(target string) (string, error) {
	const maxSymlinkHops = 40
	cur := filepath.Clean(target)
	hops := 0
	for {
		resolved, err := filepath.EvalSymlinks(cur)
		if err == nil {
			return resolved, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}

		// Walk up to the nearest path that exists via Lstat (catches dangling symlinks)
		// or whose parent we can resolve.
		var tail []string
		probe := cur
		followedDangling := false
		for {
			info, lerr := os.Lstat(probe)
			if lerr == nil {
				if info.Mode()&os.ModeSymlink != 0 {
					hops++
					if hops > maxSymlinkHops {
						return "", fmt.Errorf("too many symlink hops resolving %q", target)
					}
					linkTarget, rerr := os.Readlink(probe)
					if rerr != nil {
						return "", rerr
					}
					if !filepath.IsAbs(linkTarget) {
						linkTarget = filepath.Join(filepath.Dir(probe), linkTarget)
					}
					rejoined := filepath.Clean(linkTarget)
					for i := len(tail) - 1; i >= 0; i-- {
						rejoined = filepath.Join(rejoined, tail[i])
					}
					cur = rejoined
					followedDangling = true
					break
				}
				// probe exists and is not a symlink; resolve it and rejoin tail.
				baseResolved, rerr := filepath.EvalSymlinks(probe)
				if rerr != nil {
					return "", rerr
				}
				for i := len(tail) - 1; i >= 0; i-- {
					baseResolved = filepath.Join(baseResolved, tail[i])
				}
				return baseResolved, nil
			}
			if !errors.Is(lerr, os.ErrNotExist) {
				return "", lerr
			}
			parent := filepath.Dir(probe)
			if parent == probe {
				return cur, nil
			}
			tail = append(tail, filepath.Base(probe))
			probe = parent
		}
		if !followedDangling {
			return cur, nil
		}
	}
}

// verifyDirContained checks that targetDir does not escape absBaseDir via traversal or symlinks.
// Note: Explicit absolute config_dir paths configured by an administrator are trusted.
func verifyDirContained(absBaseDir, targetDir string) error {
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return fmt.Errorf("resolve repo config_dir: %w", err)
	}
	rel, err := filepath.Rel(absBaseDir, absTarget)
	if err != nil {
		return fmt.Errorf("repo config_dir containment check failed: %w", err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("repo config_dir %q escapes config base directory %q", targetDir, absBaseDir)
	}

	if evalBase, err := filepath.EvalSymlinks(absBaseDir); err == nil {
		evalTarget, err := evalSymlinksWithMissingLeaf(absTarget)
		if err != nil {
			return fmt.Errorf("repo config_dir containment check failed: %w", err)
		}
		symRel, err := filepath.Rel(evalBase, evalTarget)
		if err != nil || symRel == ".." || strings.HasPrefix(symRel, ".."+string(filepath.Separator)) || filepath.IsAbs(symRel) {
			return fmt.Errorf("repo config_dir %q escapes config base directory %q", targetDir, absBaseDir)
		}
	}
	return nil
}

type LimitsYAMLConfig struct {
	CPU     any    `json:"cpu" yaml:"cpu"`
	Memory  string `json:"memory" yaml:"memory"`
	Pids    int64  `json:"pids" yaml:"pids"`
	Timeout string `json:"timeout" yaml:"timeout"`
}

type RepoConfig struct {
	URL               string           `json:"url" yaml:"url"`
	ConfigDir         string           `json:"config_dir,omitempty" yaml:"config_dir,omitempty"`
	MaxConcurrentJobs int              `json:"max_concurrent_jobs,omitempty" yaml:"max_concurrent_jobs,omitempty"`
	Driver            string           `json:"driver,omitempty" yaml:"driver,omitempty"`
	Limits            LimitsYAMLConfig `json:"limits" yaml:"limits"`
	Vault             VaultYAMLConfig  `json:"vault,omitempty" yaml:"vault,omitempty"`
}

func (l LimitsYAMLConfig) Parse(errPrefix string) (*LimitsConfig, error) {
	var cpuStr string
	if l.CPU != nil {
		cpuStr = fmt.Sprintf("%v", l.CPU)
	}
	return parseLimitsFields(cpuStr, l.Memory, l.Pids, l.Timeout, errPrefix)
}

func (r *RepoConfig) ParseLimits() (*LimitsConfig, error) {
	if r == nil {
		return nil, nil
	}
	return r.Limits.Parse("parse repo limits")
}

type GlobalConfig struct {
	MaxConcurrentJobs int                 `json:"max_concurrent_jobs" yaml:"max_concurrent_jobs"`
	DefaultDriver     string              `json:"default_driver" yaml:"default_driver"`
	Retention         RetentionYAMLConfig `json:"retention" yaml:"retention"`
	Docker            DockerDriverConfig  `json:"docker,omitempty" yaml:"docker,omitempty"`
}

type SupervisorConfig struct {
	Version string                `json:"version" yaml:"version"`
	Global  GlobalConfig          `json:"global" yaml:"global"`
	Repos   map[string]RepoConfig `json:"repos" yaml:"repos"`
}

// IsMultiRepoConfig inspects the YAML file at configPath and returns true if it
// represents a multi-repo supervisor config (version: "1" and non-empty repos map).
func IsMultiRepoConfig(configPath string) bool {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return false
	}
	var raw struct {
		Version string         `yaml:"version"`
		Repos   map[string]any `yaml:"repos"`
	}
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return false
	}
	return raw.Version == "1" && len(raw.Repos) > 0
}

// LoadSupervisorConfig parses and validates a multi-repo supervisor configuration file.
func LoadSupervisorConfig(configPath string) (*SupervisorConfig, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("read supervisor config: %w", err)
	}

	var cfg SupervisorConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("unmarshal supervisor config: %w", err)
	}

	if cfg.Version != "1" {
		return nil, fmt.Errorf("invalid supervisor config version %q; expected \"1\"", cfg.Version)
	}
	if cfg.Global.MaxConcurrentJobs <= 0 {
		cfg.Global.MaxConcurrentJobs = 2
	}
	if len(cfg.Repos) == 0 {
		return nil, fmt.Errorf("invalid supervisor config: 'repos' map must not be empty")
	}

	baseDir := filepath.Dir(configPath)
	absBaseDir, err := filepath.Abs(baseDir)
	if err != nil {
		return nil, fmt.Errorf("resolve config base dir: %w", err)
	}
	for alias, repo := range cfg.Repos {
		if err := ValidateRepoAlias(alias); err != nil {
			return nil, fmt.Errorf("repo %q: %w", alias, err)
		}
		if repo.MaxConcurrentJobs <= 0 {
			repo.MaxConcurrentJobs = 1
		}
		if repo.ConfigDir == "" {
			repo.ConfigDir = filepath.Join(baseDir, "repos", alias)
			if err := verifyDirContained(absBaseDir, repo.ConfigDir); err != nil {
				return nil, fmt.Errorf("repo %q: %w", alias, err)
			}
		} else if !filepath.IsAbs(repo.ConfigDir) {
			repo.ConfigDir = filepath.Join(baseDir, repo.ConfigDir)
			if err := verifyDirContained(absBaseDir, repo.ConfigDir); err != nil {
				return nil, fmt.Errorf("repo %q: %w", alias, err)
			}
		}
		if _, err := repo.ParseLimits(); err != nil {
			return nil, fmt.Errorf("repo %q: %w", alias, err)
		}
		cfg.Repos[alias] = repo
	}

	return &cfg, nil
}

// SaveSupervisorConfig writes the supervisor configuration to configPath atomically.
func SaveSupervisorConfig(configPath string, cfg *SupervisorConfig) error {
	if cfg != nil {
		for alias := range cfg.Repos {
			if err := ValidateRepoAlias(alias); err != nil {
				return fmt.Errorf("invalid repository alias %q: %w", alias, err)
			}
		}
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0700); err != nil {
		return fmt.Errorf("create supervisor config dir: %w", err)
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal supervisor config: %w", err)
	}
	if err := writeFileAtomic(configPath, data, 0600); err != nil {
		return fmt.Errorf("write supervisor config: %w", err)
	}
	return nil
}
