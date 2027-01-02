package diagnostics

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/storage"
	"gopkg.in/yaml.v3"
)

type workflowDoc struct {
	Jobs map[string]workflowJob `yaml:"jobs"`
}

type workflowJob struct {
	RunsOn   any               `yaml:"runs-on"`
	Strategy *workflowStrategy `yaml:"strategy"`
	Steps    []workflowStep    `yaml:"steps"`
}

type workflowStrategy struct {
	Matrix any `yaml:"matrix"` // a map, or an expression
}

type workflowStep struct {
	Uses string         `yaml:"uses"`
	With map[string]any `yaml:"with"`
}

// CheckRegisteredWorkflowCaches inspects workflows in registered repos' work
// folders (and repo directories) and warns when actions/setup-go uses its own
// cache on a self-hosted runner.
func CheckRegisteredWorkflowCaches(cfgDir string) []CheckResult {
	if strings.TrimSpace(cfgDir) == "" {
		cfgDir = config.DefaultConfigDir()
	}

	repoDirs, err := storage.RepoFolders(cfgDir)
	if err != nil || len(repoDirs) == 0 {
		return nil
	}

	var warnings []CheckResult
	scannedFiles := 0
	seenFindings := map[string]bool{}

	for _, repoDir := range repoDirs {
		repoLabel := filepath.Base(repoDir)
		if repoLabel == "" || repoLabel == "." {
			repoLabel = "default"
		}

		workflowDirs := collectRepoWorkflowDirs(repoDir)
		for _, wfDir := range workflowDirs {
			entries, err := os.ReadDir(wfDir)
			if err != nil {
				continue
			}
			for _, entry := range entries {
				if entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 {
					continue
				}
				name := entry.Name()
				lower := strings.ToLower(name)
				if !strings.HasSuffix(lower, ".yml") && !strings.HasSuffix(lower, ".yaml") {
					continue
				}
				wfPath := filepath.Join(wfDir, name)
				data, err := os.ReadFile(wfPath)
				if err != nil {
					continue
				}
				scannedFiles++
				for _, hit := range findSelfHostedSetupGoCacheHits(data) {
					dedupeKey := repoLabel + "/" + name + ":" + hit
					if seenFindings[dedupeKey] {
						continue
					}
					seenFindings[dedupeKey] = true
					warnings = append(warnings, CheckResult{
						Name:    fmt.Sprintf("Workflow Cache (%s/%s)", repoLabel, name),
						Passed:  true,
						Warning: true,
						Message: fmt.Sprintf("job %q uses actions/setup-go with its own cache on [self-hosted] (cache: true, also the default from v4); set cache: false to avoid large cache archive timeouts", hit),
					})
				}
			}
		}
	}

	if len(warnings) > 0 {
		return warnings
	}
	if scannedFiles > 0 {
		return []CheckResult{{
			Name:    "Workflow Caches",
			Passed:  true,
			Message: fmt.Sprintf("checked %d workflow file(s); no actions/setup-go with its own cache on self-hosted runners", scannedFiles),
		}}
	}
	return nil
}

func collectRepoWorkflowDirs(repoDir string) []string {
	var dirs []string
	if own := filepath.Join(repoDir, ".github", "workflows"); isRealDir(own) {
		dirs = append(dirs, own)
	}

	workDir, err := storage.WorkFolder(repoDir)
	if err != nil || workDir == "" {
		return dirs
	}
	if newest := newestJobWorkflowDir(workDir); newest != "" {
		dirs = append(dirs, newest)
	}
	return dirs
}

// newestJobWorkflowDir returns the workflows of the last checkout; older job
// folders still hold workflows that the owner may have repaired since.
func newestJobWorkflowDir(workDir string) string {
	entries, err := os.ReadDir(workDir)
	if err != nil {
		return ""
	}
	newest := ""
	var newestTime time.Time
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() || name == "_temp" || name == "_actions" || name == "_actions_meta" || name == "_tool" || strings.HasPrefix(name, ".") {
			continue
		}
		info, err := entry.Info()
		if err != nil || (newest != "" && !info.ModTime().After(newestTime)) {
			continue
		}
		dir := filepath.Join(workDir, name, ".github", "workflows")
		if !isRealDir(dir) {
			continue
		}
		newest, newestTime = dir, info.ModTime()
	}
	return newest
}

func isRealDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir()
}

func findSelfHostedSetupGoCacheHits(yamlBytes []byte) []string {
	var doc workflowDoc
	if err := yaml.Unmarshal(yamlBytes, &doc); err != nil || len(doc.Jobs) == 0 {
		return nil
	}

	jobNames := make([]string, 0, len(doc.Jobs))
	for name := range doc.Jobs {
		jobNames = append(jobNames, name)
	}
	slices.Sort(jobNames)

	var hits []string
	for _, jobName := range jobNames {
		job := doc.Jobs[jobName]
		if !jobRunsOnSelfHosted(job) {
			continue
		}
		for _, step := range job.Steps {
			if isSetupGoUses(step.Uses) && usesSetupGoCache(step.Uses, step.With) {
				hits = append(hits, jobName)
				break
			}
		}
	}
	return hits
}

func jobRunsOnSelfHosted(job workflowJob) bool {
	if valueContainsSelfHosted(job.RunsOn) {
		return true
	}
	if s, ok := job.RunsOn.(string); ok && strings.Contains(strings.ToLower(s), "matrix.") && job.Strategy != nil {
		return valueContainsSelfHosted(job.Strategy.Matrix)
	}
	return false
}

func valueContainsSelfHosted(v any) bool {
	switch val := v.(type) {
	case string:
		return strings.EqualFold(strings.TrimSpace(val), "self-hosted")
	case []any:
		for _, item := range val {
			if valueContainsSelfHosted(item) {
				return true
			}
		}
	case map[string]any:
		for _, item := range val {
			if valueContainsSelfHosted(item) {
				return true
			}
		}
	}
	return false
}

func isSetupGoUses(uses string) bool {
	u := strings.ToLower(strings.TrimSpace(uses))
	return u == "actions/setup-go" || strings.HasPrefix(u, "actions/setup-go@")
}

// setup-go caches by default from v4 on; a commit or a branch counts as new.
var setupGoWithoutDefaultCache = regexp.MustCompile(`(?i)@v[123](\.\d+)*\s*$`)

func usesSetupGoCache(uses string, with map[string]any) bool {
	switch val := with["cache"].(type) {
	case nil:
		return !setupGoWithoutDefaultCache.MatchString(uses)
	case bool:
		return val
	case string:
		return strings.EqualFold(strings.TrimSpace(val), "true")
	default:
		return false
	}
}
