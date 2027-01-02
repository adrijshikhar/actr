package storage

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/web"
)

const deleteMark = ".delete-"

func (m *Manager) runCleanUp(ctx context.Context, items []web.StorageItemID) web.StorageCleanUp {
	result := web.StorageCleanUp{State: "done", Items: items}
	if slices.Contains(items, web.StorageDaemonLog) {
		m.emptyLog(&result)
	}
	if !slices.ContainsFunc(items, func(id web.StorageItemID) bool { return id != web.StorageDaemonLog }) {
		return result
	}
	folders, err := m.workFolders()
	if err != nil {
		logger.Error("storage: cannot find the work folders", "error", err)
		result.State, result.Error = "failed", "The configuration could not be read."
		return result
	}
	sizes := newSizer()
	for _, folder := range folders {
		if !m.cleanFolder(ctx, folder, items, sizes, &result) {
			break
		}
	}
	return result
}

// cleanFolder lists first and asks for the running jobs afterwards, so that a job
// which starts in between has nothing in the list. It returns false to stop.
func (m *Manager) cleanFolder(ctx context.Context, folder string, items []web.StorageItemID, sizes *sizer, result *web.StorageCleanUp) bool {
	targets := listFolder(folder)
	jobs, err := m.runningJobs(ctx)
	if err != nil {
		result.State, result.Error = "failed", "Cannot tell which jobs are running."
		return false
	}
	root, err := os.OpenRoot(folder) // nothing below can leave the work folder
	if err != nil {
		logger.Error("storage: cannot open work folder", "error", err)
		result.Failed++
		return true
	}
	defer func() {
		if err := root.Close(); err != nil {
			logger.Warn("storage: cannot close work folder", "error", err)
		}
	}()

	busy := protect(jobs)
	var shared []string
	// Shared folders first: their check is the one that gets old.
	for _, t := range targets {
		if t.item == web.StorageJobFolders || !slices.Contains(items, t.item) {
			continue
		}
		// Asked again before each rename: a job may have started since.
		now, err := m.runningJobs(ctx)
		if err != nil {
			result.State, result.Error = "failed", "Cannot tell which jobs are running."
			break
		}
		if len(now) > 0 {
			result.State, result.Error = "failed", "A job started, so shared downloads were kept."
			break
		}
		rel, err := setAside(root, t.rel)
		if err != nil {
			logger.Error("storage: cannot set a folder aside", "error", err)
			result.Failed++
			continue
		}
		shared = append(shared, rel)
	}
	for _, rel := range shared {
		deleteTarget(root, folder, rel, sizes, result)
	}
	if !slices.Contains(items, web.StorageJobFolders) {
		return true
	}
	for _, t := range targets {
		if t.item != web.StorageJobFolders || busy.has(t.name()) {
			continue
		}
		// Without its _temp folder a job folder that could not be deleted would never be found again.
		if t.rel != t.name() && hasFolderWith(folder, jobSuffix(t.name())) {
			continue
		}
		deleteTarget(root, folder, t.rel, sizes, result)
	}
	return true
}

func hasFolderWith(folder, suffix string) bool {
	return suffix != "" && slices.ContainsFunc(readDir(folder), func(entry fs.DirEntry) bool {
		return entry.IsDir() && strings.HasSuffix(entry.Name(), suffix)
	})
}

// setAside renames a shared folder, so that a job that starts now sees a clean state.
func setAside(root *os.Root, name string) (string, error) {
	if strings.Contains(name, deleteMark) { // left over from a clean-up that crashed
		return name, nil
	}
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("random name: %w", err)
	}
	aside := fmt.Sprintf(".%s%s%x", name, deleteMark, random)
	if err := root.Rename(name, aside); err != nil {
		return "", fmt.Errorf("rename: %w", err)
	}
	return aside, nil
}

func deleteTarget(root *os.Root, folder, rel string, sizes *sizer, result *web.StorageCleanUp) {
	path := filepath.Join(folder, rel)
	before := sizes.size(path)
	err := root.RemoveAll(rel)
	if errors.Is(err, fs.ErrPermission) {
		makeWritable(root, folder, rel)
		err = root.RemoveAll(rel)
	}
	if err != nil {
		logger.Warn("storage: cannot delete", "error", err)
		result.Failed++
		before -= min(before, newSizer().size(path))
	}
	result.FreedBytes += before
}

// makeWritable opens up read-only folders and files, which Go's module cache has. Links are not followed.
func makeWritable(root *os.Root, folder, rel string) {
	err := filepath.WalkDir(filepath.Join(folder, rel), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // what stays unreadable makes the second delete fail, which is counted
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		below, err := filepath.Rel(folder, path)
		if err != nil {
			return fmt.Errorf("relative path: %w", err)
		}
		info, err := entry.Info()
		if err != nil {
			return nil //nolint:nilerr // the second delete reports it
		}
		addPerm := os.FileMode(0o200)
		if entry.IsDir() {
			addPerm = 0o700
		}
		if err := root.Chmod(below, info.Mode().Perm()|addPerm); err != nil {
			logger.Warn("storage: cannot make entry writable", "error", err)
		}
		return nil
	})
	if err != nil {
		logger.Warn("storage: cannot make entries writable", "error", err)
	}
}

// SafeRemoveAll deletes rel inside rootDir using os.OpenRoot containment and
// read-only entry handling. It rejects symlinks along rootDir or rel.
func SafeRemoveAll(rootDir, rel string) (int64, error) {
	if rootDir == "" {
		return 0, errors.New("root directory must not be empty")
	}
	if rel == "" || rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return 0, fmt.Errorf("invalid relative cleanup target %q", rel)
	}

	rootInfo, err := os.Lstat(rootDir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("stat root %q: %w", rootDir, err)
	}
	if rootInfo.Mode()&os.ModeSymlink != 0 {
		return 0, fmt.Errorf("refusing symlink root %q", rootDir)
	}

	cur := rootDir
	for _, seg := range strings.Split(filepath.Clean(rel), string(filepath.Separator)) {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return 0, fmt.Errorf("invalid relative cleanup target %q", rel)
		}
		cur = filepath.Join(cur, seg)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil
		}
		if err != nil {
			return 0, fmt.Errorf("stat target %q: %w", cur, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return 0, fmt.Errorf("refusing symlink target %q", cur)
		}
	}

	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return 0, fmt.Errorf("open root %q: %w", rootDir, err)
	}
	defer func() {
		if cerr := root.Close(); cerr != nil {
			logger.Warn("storage: cannot close root", "error", cerr)
		}
	}()

	targetPath := filepath.Join(rootDir, rel)
	before := newSizer().size(targetPath)
	err = root.RemoveAll(rel)
	if errors.Is(err, fs.ErrPermission) {
		makeWritable(root, rootDir, rel)
		err = root.RemoveAll(rel)
	}
	if err != nil {
		after := newSizer().size(targetPath)
		return before - min(before, after), fmt.Errorf("remove %q: %w", targetPath, err)
	}
	return before, nil
}

// emptyLog truncates the daemon log: the service holds the file open, so it must stay.
func (m *Manager) emptyLog(result *web.StorageCleanUp) {
	info, err := os.Lstat(m.opts.LogPath)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return
	}
	size := newSizer().size(m.opts.LogPath)
	if err == nil {
		err = os.Truncate(m.opts.LogPath, 0)
	}
	if err != nil {
		logger.Error("storage: cannot empty the daemon log", "error", err)
		result.Failed++
		return
	}
	result.FreedBytes += size
}
