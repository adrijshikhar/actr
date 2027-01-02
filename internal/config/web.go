package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"gopkg.in/yaml.v3"
)

// WebConfigFile is the filename for standalone web dashboard configuration.
const WebConfigFile = "web.yaml"

// WebYAMLConfig holds optional web dashboard settings for headless or managed
// deployments across macOS, Linux, and Android/Termux.
type WebYAMLConfig struct {
	Name      string `json:"name,omitempty" yaml:"name,omitempty"`
	Host      string `json:"host,omitempty" yaml:"host,omitempty"`
	Port      *int   `json:"port,omitempty" yaml:"port,omitempty"`
	PublicURL string `json:"public_url,omitempty" yaml:"public_url,omitempty"`
	AllowHTTP bool   `json:"allow_http,omitempty" yaml:"allow_http,omitempty"`
}

func isNameRune(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-'
}

// ValidateName checks that a name uses 1 to 40 lowercase letters, digits, or
// hyphens, with no hyphen at either end.
func ValidateName(name string) error {
	if len(name) < 1 || len(name) > 40 {
		return fmt.Errorf("invalid name %q: must be 1 to 40 characters", name)
	}
	if name[0] == '-' || name[len(name)-1] == '-' {
		return fmt.Errorf("invalid name %q: must not start or end with '-'", name)
	}
	for _, r := range name {
		if !isNameRune(r) {
			return fmt.Errorf("invalid name %q: use only a-z, 0-9, and '-'", name)
		}
	}
	return nil
}

// NameFromHost derives a valid name from a hostname.
func NameFromHost(hostname string) string {
	if dot := strings.IndexByte(hostname, '.'); dot >= 0 {
		hostname = hostname[:dot]
	}
	hostname = strings.ToLower(hostname)
	var b strings.Builder
	b.Grow(len(hostname))
	for _, r := range hostname {
		if isNameRune(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	s := b.String()
	if len(s) > 40 {
		s = s[:40]
	}
	s = strings.Trim(s, "-")
	if s == "" {
		return "actr"
	}
	return s
}

func validatePublicURL(raw string) error {
	for _, r := range raw {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return fmt.Errorf("invalid public_url %q: must not contain whitespace or control characters", raw)
		}
	}
	if strings.Contains(raw, "#") {
		return fmt.Errorf("invalid public_url %q: fragment is not allowed", raw)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid public_url %q: %w", raw, err)
	}
	if u.Scheme != "https" || u.Opaque != "" {
		return fmt.Errorf("invalid public_url %q: must use https://", raw)
	}
	if u.User != nil {
		return fmt.Errorf("invalid public_url %q: user info is not allowed", raw)
	}
	if u.Hostname() == "" || strings.HasSuffix(u.Host, ":") {
		return fmt.Errorf("invalid public_url %q: missing host", raw)
	}
	if portStr := u.Port(); portStr != "" {
		p, err := strconv.Atoi(portStr)
		if err != nil || p < 1 || p > 65535 {
			return fmt.Errorf("invalid public_url %q: invalid port %q", raw, portStr)
		}
	}
	if u.Path != "" || u.RawPath != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" {
		return fmt.Errorf("invalid public_url %q: must be https://host[:port] with no path, query, or fragment", raw)
	}
	return nil
}

// Validate checks that configured web settings are within valid bounds.
func (w WebYAMLConfig) Validate() error {
	if w.Port != nil && (*w.Port < 0 || *w.Port > 65535) {
		return fmt.Errorf("invalid web port %d; must be between 0 and 65535", *w.Port)
	}
	for _, r := range w.Host {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return fmt.Errorf("invalid web host %q", w.Host)
		}
	}
	if w.Name != "" {
		if err := ValidateName(w.Name); err != nil {
			return err
		}
	}
	if w.PublicURL != "" {
		if err := validatePublicURL(w.PublicURL); err != nil {
			return err
		}
	}
	return nil
}

// LoadWebYAMLConfig reads and validates web.yaml inside dir. Without the file it
// returns a zero WebYAMLConfig and nil error.
func LoadWebYAMLConfig(dir string) (WebYAMLConfig, error) {
	path := filepath.Join(dir, WebConfigFile)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return WebYAMLConfig{}, nil
	}
	if err != nil {
		return WebYAMLConfig{}, fmt.Errorf("read %s: %w", path, err)
	}
	var cfg WebYAMLConfig
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return WebYAMLConfig{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if err := cfg.Validate(); err != nil {
		return WebYAMLConfig{}, fmt.Errorf("validate %s: %w", path, err)
	}
	return cfg, nil
}

// SaveWebConfig validates cfg, ensures dir exists with mode 0700, and writes
// web.yaml atomically with mode 0600.
func SaveWebConfig(dir string, cfg WebYAMLConfig) error {
	if err := cfg.Validate(); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir %s: %w", dir, err)
	}
	// shortcut: comments in web.yaml are lost on rewrite; edit the YAML tree if someone needs them.
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", WebConfigFile, err)
	}
	path := filepath.Join(dir, WebConfigFile)
	if err := WriteFileAtomic(path, data, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}
