package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	DefaultMaxRuns            = 50
	DefaultMaxDiskMB          = 200
	DefaultMaxDiskMBMultiRepo = 500
	DefaultMaxTelemetryDays   = 30
)

// WithDefaults fills the limits that are not set. The daemon and the dashboard both use it.
func (r RetentionYAMLConfig) WithDefaults(multiRepo bool) RetentionYAMLConfig {
	if r.MaxRuns <= 0 {
		r.MaxRuns = DefaultMaxRuns
	}
	if r.MaxDiskMB <= 0 {
		r.MaxDiskMB = DefaultMaxDiskMB
		if multiRepo {
			r.MaxDiskMB = DefaultMaxDiskMBMultiRepo
		}
	}
	if r.MaxTelemetryDays <= 0 {
		r.MaxTelemetryDays = DefaultMaxTelemetryDays
	}
	return r
}

// retentionFile names the file that the daemon reads: a config for several repositories
// wins, else the first that exists. With no file it is the config.yaml that would be made.
func retentionFile(cfgDir string) (path string, multiRepo, exists bool, err error) {
	names := []string{filepath.Join(cfgDir, "config.yaml"), filepath.Join(cfgDir, "config.yml")}
	for _, p := range names {
		if IsMultiRepoConfig(p) {
			return p, true, true, nil
		}
	}
	for _, p := range names {
		_, err := os.Stat(p)
		if err == nil {
			return p, false, true, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", false, false, fmt.Errorf("check config file: %w", err)
		}
	}
	return names[0], false, false, nil
}

func readRetention(path string, multiRepo bool) (RetentionYAMLConfig, error) {
	if multiRepo {
		cfg, err := LoadSupervisorConfig(path)
		if err != nil {
			return RetentionYAMLConfig{}, err
		}
		return cfg.Global.Retention, nil
	}
	cfg, err := LoadYAMLConfig(path)
	if err != nil {
		return RetentionYAMLConfig{}, err
	}
	return cfg.Retention, nil
}

// LoadRetention returns the limits that a daemon started now would use.
func LoadRetention(cfgDir string) (RetentionYAMLConfig, bool, error) {
	path, multiRepo, exists, err := retentionFile(cfgDir)
	if err != nil {
		return RetentionYAMLConfig{}, false, err
	}
	var retention RetentionYAMLConfig
	if exists {
		if retention, err = readRetention(path, multiRepo); err != nil {
			return RetentionYAMLConfig{}, false, err
		}
	}
	return retention.WithDefaults(multiRepo), multiRepo, nil
}

// SaveRetention changes max_runs, max_disk_mb and max_telemetry_days and nothing else.
func SaveRetention(cfgDir string, maxRuns int, maxDiskMB int64, maxTelemetryDays int) error {
	path, multiRepo, exists, err := retentionFile(cfgDir)
	if err != nil {
		return err
	}
	var old []byte
	mode := os.FileMode(0o600)
	if exists {
		if _, err := readRetention(path, multiRepo); err != nil {
			return err
		}
		info, err := os.Stat(path)
		if err != nil {
			return fmt.Errorf("check config file: %w", err)
		}
		mode = info.Mode().Perm()
		if old, err = os.ReadFile(path); err != nil {
			return fmt.Errorf("read config file: %w", err)
		}
	}
	data, err := editRetention(old, multiRepo, []yamlInt{
		{"max_runs", int64(maxRuns)},
		{"max_disk_mb", maxDiskMB},
		{"max_telemetry_days", int64(maxTelemetryDays)},
	})
	if err != nil {
		return fmt.Errorf("edit config file: %w", err)
	}
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	if err := WriteFileAtomic(linkTarget(path), data, mode); err != nil {
		return fmt.Errorf("write config file: %w", err)
	}
	return nil
}

// linkTarget follows a link whose target does not exist yet; WriteFileAtomic follows the others.
func linkTarget(path string) string {
	target, err := os.Readlink(path)
	if err != nil {
		return path
	}
	if _, err := os.Stat(path); err == nil {
		return path
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	return target
}

type yamlInt struct {
	key   string
	value int64
}

func editRetention(old []byte, multiRepo bool, values []yamlInt) ([]byte, error) {
	var doc yaml.Node
	decoder := yaml.NewDecoder(bytes.NewReader(old))
	if err := decoder.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if err := decoder.Decode(new(yaml.Node)); !errors.Is(err, io.EOF) {
		return nil, errors.New("the file holds more than one document")
	}
	// A file with no content but comments has no node to keep them in: append to the text.
	var prefix []byte
	if doc.Kind == 0 {
		if len(old) > 0 {
			prefix = append(bytes.TrimRight(old, "\n"), '\n')
		}
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	}
	if err := setLimits(doc.Content[0], multiRepo, values); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	encoder := yaml.NewEncoder(&out)
	encoder.SetIndent(indentOf(old))
	if err := encoder.Encode(&doc); err != nil {
		return nil, err
	}
	if err := encoder.Close(); err != nil {
		return nil, err
	}
	data := append(prefix, out.Bytes()...)
	return data, checkNothingLost(old, data, multiRepo, values)
}

func setLimits(root *yaml.Node, multiRepo bool, values []yamlInt) error {
	keys := []string{"retention"}
	if multiRepo {
		keys = []string{"global", "retention"}
	}
	node := root
	for _, key := range keys {
		if node.Kind != yaml.MappingNode {
			return errors.New("expected a mapping")
		}
		node = childOf(node, key)
		if node.Kind == yaml.ScalarNode && node.Tag == "!!null" {
			node.Kind, node.Tag, node.Value, node.Style = yaml.MappingNode, "!!map", "", 0
		}
	}
	if node.Kind != yaml.MappingNode {
		return errors.New("the retention section is not a mapping")
	}
	for _, v := range values {
		child := childOf(node, v.key)
		if child.Kind != yaml.ScalarNode {
			return fmt.Errorf("%s is not a number", v.key)
		}
		child.Tag, child.Value, child.Style = "!!int", strconv.FormatInt(v.value, 10), 0
	}
	return nil
}

// childOf returns the value of key in the mapping, adding an empty one when it is missing.
func childOf(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	value := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
	mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
	return value
}

var firstIndent = regexp.MustCompile(`(?m)^( +)[^ #\r\n-]`)

func indentOf(data []byte) int {
	if match := firstIndent.FindSubmatch(data); match != nil {
		return len(match[1])
	}
	return 2
}

var yamlComment = regexp.MustCompile(`(?m)(?:^|[ \t])(#[^\r\n]*)`)

// checkNothingLost refuses an edit where the encoder dropped a comment or changed another value.
func checkNothingLost(old, data []byte, multiRepo bool, values []yamlInt) error {
	for _, match := range yamlComment.FindAllSubmatch(old, -1) {
		if !strings.Contains(string(data), strings.TrimSpace(string(match[1]))) {
			return errors.New("a comment would be lost")
		}
	}
	var docs [2]map[string]any
	for i, content := range [][]byte{old, data} {
		if err := yaml.Unmarshal(content, &docs[i]); err != nil {
			return err
		}
		docs[i] = withoutLimits(docs[i], multiRepo, values)
	}
	if !reflect.DeepEqual(docs[0], docs[1]) {
		return errors.New("another setting would change")
	}
	return nil
}

func withoutLimits(doc map[string]any, multiRepo bool, values []yamlInt) map[string]any {
	if doc == nil {
		doc = map[string]any{}
	}
	parent := doc
	if multiRepo {
		parent, _ = doc["global"].(map[string]any)
	}
	if parent != nil {
		section, _ := parent["retention"].(map[string]any)
		for _, v := range values {
			delete(section, v.key)
		}
		if len(section) == 0 {
			delete(parent, "retention")
		}
	}
	if multiRepo && len(parent) == 0 {
		delete(doc, "global")
	}
	return doc
}
