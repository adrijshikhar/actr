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

// splitPathComponents splits p (after removing any volume prefix) into non-empty,
// non-"." path components while preserving ".." so symlinks preceding ".." are
// resolved before parent traversal is applied.
func splitPathComponents(p string) []string {
	var parts []string
	start := 0
	for i := 0; i <= len(p); i++ {
		if i == len(p) || p[i] == '/' || p[i] == filepath.Separator {
			seg := p[start:i]
			if seg != "" && seg != "." {
				parts = append(parts, seg)
			}
			start = i + 1
		}
	}
	return parts
}

// evalSymlinksWithMissingLeaf resolves symlinks for target component by component.
// It preserves ".." until preceding symlinks have been expanded so dangling symlinks
// or missing leaf directories cannot bypass containment checks via lexical cleaning.
func evalSymlinksWithMissingLeaf(target string) (string, error) {
	const maxSymlinkHops = 40

	rawPath := target
	if !filepath.IsAbs(rawPath) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		rawPath = wd + string(filepath.Separator) + rawPath
	}

	vol := filepath.VolumeName(rawPath)
	root := vol + string(filepath.Separator)
	remaining := splitPathComponents(rawPath[len(vol):])

	var resolvedParts []string
	missing := false
	hops := 0

	buildPath := func() string {
		if len(resolvedParts) == 0 {
			return root
		}
		return root + strings.Join(resolvedParts, string(filepath.Separator))
	}

	for len(remaining) > 0 {
		comp := remaining[0]
		remaining = remaining[1:]

		if comp == ".." {
			if len(resolvedParts) > 0 {
				resolvedParts = resolvedParts[:len(resolvedParts)-1]
			}
			if missing {
				if _, err := os.Lstat(buildPath()); err == nil {
					missing = false
				} else if !errors.Is(err, os.ErrNotExist) {
					return "", err
				}
			}
			continue
		}

		if missing {
			resolvedParts = append(resolvedParts, comp)
			continue
		}

		candidate := buildPath()
		if candidate == root {
			candidate = root + comp
		} else {
			candidate = candidate + string(filepath.Separator) + comp
		}

		info, err := os.Lstat(candidate)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				resolvedParts = append(resolvedParts, comp)
				missing = true
				continue
			}
			return "", err
		}

		if info.Mode()&os.ModeSymlink != 0 {
			hops++
			if hops > maxSymlinkHops {
				return "", fmt.Errorf("too many symlink hops resolving %q", target)
			}
			linkTarget, err := os.Readlink(candidate)
			if err != nil {
				return "", err
			}
			var targetParts []string
			if filepath.IsAbs(linkTarget) {
				tVol := filepath.VolumeName(linkTarget)
				vol = tVol
				root = vol + string(filepath.Separator)
				resolvedParts = nil
				targetParts = splitPathComponents(linkTarget[len(tVol):])
			} else {
				targetParts = splitPathComponents(linkTarget)
			}
			next := make([]string, 0, len(targetParts)+len(remaining))
			next = append(next, targetParts...)
			next = append(next, remaining...)
			remaining = next
			continue
		}

		resolvedParts = append(resolvedParts, comp)
	}

	return buildPath(), nil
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
		evalTarget, err := evalSymlinksWithMissingLeaf(targetDir)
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
	Cache             CacheYAMLConfig  `json:"cache,omitempty" yaml:"cache,omitempty"`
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

// WebYAMLConfig holds optional web dashboard settings for headless or managed
// deployments across macOS, Linux, and Android/Termux.
type WebYAMLConfig struct {
	Host         string `json:"host,omitempty" yaml:"host,omitempty"`
	Port         *int   `json:"port,omitempty" yaml:"port,omitempty"`
	SecureCookie *bool  `json:"secure_cookie,omitempty" yaml:"secure_cookie,omitempty"`
	NoOpen       *bool  `json:"no_open,omitempty" yaml:"no_open,omitempty"`
	AuthToken    string `json:"auth_token,omitempty" yaml:"auth_token,omitempty"`
}

// Validate checks that configured web settings are within valid bounds.
func (w WebYAMLConfig) Validate() error {
	if w.Port != nil && (*w.Port < 0 || *w.Port > 65535) {
		return fmt.Errorf("invalid web port %d; must be between 0 and 65535", *w.Port)
	}
	return nil
}

// LoadWebYAMLConfig reads global.web from config.yaml or config.yml inside
// configDir. It returns a zero WebYAMLConfig and nil error when neither file exists.
func LoadWebYAMLConfig(configDir string) (WebYAMLConfig, error) {
	for _, name := range []string{"config.yaml", "config.yml"} {
		path := filepath.Join(configDir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return WebYAMLConfig{}, fmt.Errorf("read %s: %w", path, err)
		}
		var raw struct {
			Global struct {
				Web WebYAMLConfig `yaml:"web"`
			} `yaml:"global"`
		}
		if err := yaml.Unmarshal(data, &raw); err != nil {
			return WebYAMLConfig{}, fmt.Errorf("parse %s: %w", path, err)
		}
		return raw.Global.Web, nil
	}
	return WebYAMLConfig{}, nil
}

type GlobalConfig struct {
	MaxConcurrentJobs int                 `json:"max_concurrent_jobs" yaml:"max_concurrent_jobs"`
	DefaultDriver     string              `json:"default_driver" yaml:"default_driver"`
	Retention         RetentionYAMLConfig `json:"retention" yaml:"retention"`
	Cache             CacheYAMLConfig     `json:"cache,omitempty" yaml:"cache,omitempty"`
	Docker            DockerDriverConfig  `json:"docker,omitempty" yaml:"docker,omitempty"`
	Web               WebYAMLConfig       `json:"web,omitempty" yaml:"web,omitempty"`
}

type SupervisorConfig struct {
	Version   string                `json:"version" yaml:"version"`
	Global    GlobalConfig          `json:"global" yaml:"global"`
	Repos     map[string]RepoConfig `json:"repos" yaml:"repos"`
	ConfigDir string                `json:"-" yaml:"-"`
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
	if err := cfg.Global.Retention.Validate(); err != nil {
		return nil, fmt.Errorf("global retention: %w", err)
	}
	if err := cfg.Global.Web.Validate(); err != nil {
		return nil, err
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
	cfg.ConfigDir = absBaseDir
	if err := cfg.Global.Cache.Validate(absBaseDir); err != nil {
		return nil, fmt.Errorf("global cache: %w", err)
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
			rawConfigDir := baseDir + string(filepath.Separator) + repo.ConfigDir
			if err := verifyDirContained(absBaseDir, rawConfigDir); err != nil {
				return nil, fmt.Errorf("repo %q: %w", alias, err)
			}
			repo.ConfigDir = filepath.Join(baseDir, repo.ConfigDir)
		}
		if _, err := repo.ParseLimits(); err != nil {
			return nil, fmt.Errorf("repo %q: %w", alias, err)
		}
		if _, err := ResolveRepoCacheConfig(absBaseDir, cfg.Global.Cache, repo.Cache); err != nil {
			return nil, fmt.Errorf("repo %q cache: %w", alias, err)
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
