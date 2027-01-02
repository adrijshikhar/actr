package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
)

// RepoFolders returns the config dir of every configured repository, or [configDir] in single-repo mode.
func RepoFolders(configDir string) ([]string, error) {
	return repoFolders(configDir)
}

// WorkFolder resolves the work folder of one repository as the daemon does.
func WorkFolder(repoDir string) (string, error) {
	return workFolder(repoDir)
}

// repoFolders returns the config dir of every repository. The config is
// read on each call: the page lives longer than a config.
func repoFolders(configDir string) ([]string, error) {
	// The same choice as the daemon makes in `actr run`.
	for _, name := range []string{"config.yaml", "config.yml"} {
		path := filepath.Join(configDir, name)
		if !config.IsMultiRepoConfig(path) {
			continue
		}
		cfg, err := config.LoadSupervisorConfig(path)
		if err != nil {
			return nil, fmt.Errorf("load config: %w", err)
		}
		dirs := make([]string, 0, len(cfg.Repos))
		for _, repo := range cfg.Repos {
			dirs = append(dirs, repo.ConfigDir)
		}
		return dirs, nil
	}
	return []string{configDir}, nil
}

// workFolder resolves the work folder of one repository as the daemon does.
func workFolder(repoDir string) (string, error) {
	folder := "_work"
	runner, err := config.LoadRunnerConfig(repoDir)
	switch {
	case err == nil && runner.WorkFolder != "":
		folder = runner.WorkFolder
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		// The configured folder is unknown, and _work may be someone else's.
		return "", fmt.Errorf("work folder: %w", err)
	}
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(repoDir, folder)
	}
	return folder, nil
}

// workFolders returns the work folders that are safe to look into, links resolved, each once.
func (m *Manager) workFolders() ([]string, error) {
	repos, err := repoFolders(m.opts.ConfigDir)
	if err != nil {
		return nil, err
	}
	keep := append([]string{m.opts.HomeDir, m.opts.ConfigDir}, repos...)
	var folders []string
	var seen []fs.FileInfo
	for _, repo := range repos {
		folder, err := workFolder(repo)
		if err != nil {
			logger.Warn("storage: work folder left alone", "error", err)
			continue
		}
		path, info, err := checkWorkFolder(folder, keep)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			logger.Warn("storage: work folder left alone", "error", err)
			continue
		}
		if !containsFile(seen, info) {
			seen = append(seen, info)
			folders = append(folders, path)
		}
	}
	return folders, nil
}

// checkWorkFolder refuses a folder that is, or holds, one of the folders to keep
// (the root holds all of them), and a folder without _temp.
func checkWorkFolder(folder string, keep []string) (string, fs.FileInfo, error) {
	path, err := filepath.EvalSymlinks(folder)
	if err != nil {
		return "", nil, fmt.Errorf("resolve work folder: %w", err)
	}
	if path, err = filepath.Abs(path); err != nil {
		return "", nil, fmt.Errorf("resolve work folder: %w", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", nil, fmt.Errorf("read work folder: %w", err)
	}
	if filepath.Dir(path) == path {
		return "", nil, errors.New("the work folder is the root folder")
	}
	for _, dir := range keep {
		if dir == "" {
			return "", nil, errors.New("a folder to keep is unknown")
		}
		real, err := filepath.EvalSymlinks(dir)
		if errors.Is(err, fs.ErrNotExist) {
			real = dir
		} else if err != nil {
			return "", nil, fmt.Errorf("resolve folder to keep: %w", err)
		}
		if holds(info, real) {
			return "", nil, errors.New("the work folder holds the home or config folder")
		}
	}
	temp, err := os.Lstat(filepath.Join(path, "_temp"))
	if err != nil || !temp.IsDir() {
		// Not wrapped: a folder without _temp is refused, not missing.
		return "", nil, errors.New("the work folder has no _temp folder")
	}
	return path, info, nil
}

// holds reports whether dir or one of its parents is the folder; SameFile also
// works where names differ only in case.
func holds(folder fs.FileInfo, dir string) bool {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return true
	}
	for {
		if info, err := os.Stat(dir); err == nil && os.SameFile(folder, info) {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		dir = parent
	}
}

func containsFile(list []fs.FileInfo, info fs.FileInfo) bool {
	for _, other := range list {
		if os.SameFile(other, info) {
			return true
		}
	}
	return false
}
