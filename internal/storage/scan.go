package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
)

const scanWorkers = 4

var (
	jobFolderName = regexp.MustCompile(`.-[0-9a-f]{8}$`)
	// sharedNames are the folders that jobs share. actions_meta goes first, so that
	// an interrupted clean-up never leaves a "downloaded" marker without its action.
	sharedNames = []struct {
		name string
		item web.StorageItemID
	}{{"_actions_meta", web.StorageActions}, {"_actions", web.StorageActions}, {"_tool", web.StorageTools}}
)

// target is one thing that a clean-up can delete.
type target struct {
	item   web.StorageItemID
	folder string // the work folder; empty for the daemon log
	rel    string // below the work folder; the whole path for the daemon log
	bytes  int64
}

func (t target) name() string { return filepath.Base(t.rel) }

func (t target) path() string { return filepath.Join(t.folder, t.rel) }

// listFolder lists what a clean-up may delete in one work folder. Nothing else
// in the folder is ever touched.
func listFolder(folder string) []target {
	var targets []target
	add := func(item web.StorageItemID, rel string) {
		targets = append(targets, target{item: item, folder: folder, rel: rel})
	}
	temps := readDir(filepath.Join(folder, "_temp"))
	jobs := map[string]bool{}
	for _, entry := range temps {
		jobs[jobSuffix(entry.Name())] = true
	}
	for _, entry := range readDir(folder) {
		// The job's folder in _temp proves that actr made this one. A link is not a folder here.
		if name := entry.Name(); entry.IsDir() && jobFolderName.MatchString(name) && jobs[name[len(name)-9:]] {
			add(web.StorageJobFolders, name)
		}
	}
	for _, entry := range temps {
		add(web.StorageJobFolders, filepath.Join("_temp", entry.Name()))
	}
	for _, shared := range sharedNames {
		for _, entry := range readDir(folder) {
			name := entry.Name()
			if entry.IsDir() && (name == shared.name || strings.HasPrefix(name, "."+shared.name+deleteMark)) {
				add(shared.item, name)
			}
		}
	}
	return targets
}

func readDir(path string) []fs.DirEntry {
	entries, err := os.ReadDir(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		logger.Warn("storage: cannot list folder", "error", err)
	}
	return entries
}

// sizer counts disk usage and a hard-linked file once.
type sizer struct {
	mu   sync.Mutex
	seen map[fileID]bool
}

func newSizer() *sizer { return &sizer{seen: map[fileID]bool{}} }

// counted remembers shared files. It also looks up files that have one name now,
// because a clean-up may have just deleted the other one.
func (s *sizer) counted(id fileID, linked bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	counted := s.seen[id]
	if linked {
		s.seen[id] = true
	}
	return counted
}

// size does not follow links. What cannot be read counts as nothing.
func (s *sizer) size(path string) int64 {
	var total int64
	err := filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // unreadable or just deleted: the rest still counts
		}
		info, err := entry.Info()
		if err != nil {
			return nil //nolint:nilerr // just deleted: nothing to count
		}
		bytes, id, linked := diskUsage(info)
		if !info.IsDir() && s.counted(id, linked) {
			return nil //nolint:nilerr // just deleted: nothing to count
		}
		total += bytes
		return nil
	})
	if err != nil {
		logger.Warn("storage: cannot measure folder", "error", err)
	}
	return total
}

// MeasureDir measures disk usage of path without following symlinks.
// Returns 0, nil when path does not exist, and an error if path is a symlink.
func MeasureDir(path string) (int64, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return 0, fmt.Errorf("refusing to measure symlink %q", path)
	}
	return newSizer().size(path), nil
}

// MeasureFile returns disk usage of a regular file without following symlinks.
func MeasureFile(path string) (int64, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, nil
	}
	bytes, _, _ := diskUsage(info)
	return bytes, nil
}

// CountStaleWorkDirs counts non-running job workspaces and measures their disk usage across configured repos.
func CountStaleWorkDirs(configDir string, runningJobs []*monitor.JobInfo) (count int, bytes int64, err error) {
	repos, err := repoFolders(configDir)
	if err != nil {
		return 0, 0, err
	}
	busy := protect(runningJobs)
	sizes := newSizer()
	var seen []fs.FileInfo

	for _, repo := range repos {
		folder, err := workFolder(repo)
		if err != nil {
			continue
		}
		info, err := os.Lstat(folder)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if containsFile(seen, info) {
			continue
		}
		seen = append(seen, info)

		for _, entry := range readDir(folder) {
			name := entry.Name()
			if entry.IsDir() && jobFolderName.MatchString(name) && !busy.has(name) {
				count++
			}
		}
		for _, t := range listFolder(folder) {
			if t.item == web.StorageJobFolders && !busy.has(t.name()) {
				bytes += sizes.size(t.path())
			}
		}
	}
	return count, bytes, nil
}

// StaleWorkDir describes one completed job workspace (and optional _temp directory)
// that does not match any active or queued job.
type StaleWorkDir struct {
	WorkFolder string
	Rel        string
	TempRel    string
	Bytes      int64
	ModTime    time.Time
}

// ListStaleWorkDirs discovers non-running job workspaces across configured repos.
func ListStaleWorkDirs(configDir string, runningJobs []*monitor.JobInfo) ([]StaleWorkDir, error) {
	repos, err := repoFolders(configDir)
	if err != nil {
		return nil, err
	}
	busy := protect(runningJobs)
	sizes := newSizer()
	var seen []fs.FileInfo
	var out []StaleWorkDir

	for _, repo := range repos {
		folder, err := workFolder(repo)
		if err != nil {
			continue
		}
		info, err := os.Lstat(folder)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if containsFile(seen, info) {
			continue
		}
		seen = append(seen, info)

		targets := listFolder(folder)
		tempBySuffix := make(map[string]target)
		for _, t := range targets {
			if t.item == web.StorageJobFolders && t.rel != t.name() && !busy.has(t.name()) {
				tempBySuffix[jobSuffix(t.name())] = t
			}
		}
		for _, t := range targets {
			if t.item != web.StorageJobFolders || t.rel != t.name() || busy.has(t.name()) {
				continue
			}
			suffix := t.name()[len(t.name())-9:]
			totalBytes := sizes.size(t.path())
			var tempRel string
			if tt, ok := tempBySuffix[suffix]; ok {
				tempRel = tt.rel
				totalBytes += sizes.size(tt.path())
				delete(tempBySuffix, suffix)
			}
			var modTime time.Time
			if fi, err := os.Lstat(t.path()); err == nil {
				modTime = fi.ModTime()
			}
			out = append(out, StaleWorkDir{
				WorkFolder: folder,
				Rel:        t.rel,
				TempRel:    tempRel,
				Bytes:      totalBytes,
				ModTime:    modTime,
			})
		}
		for _, tt := range tempBySuffix {
			var modTime time.Time
			if fi, err := os.Lstat(tt.path()); err == nil {
				modTime = fi.ModTime()
			}
			out = append(out, StaleWorkDir{
				WorkFolder: folder,
				Rel:        tt.rel,
				Bytes:      sizes.size(tt.path()),
				ModTime:    modTime,
			})
		}
	}
	return out, nil
}

func (m *Manager) startScanLocked() {
	if m.scanning {
		return
	}
	m.scanning = true
	generation := m.generation
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		targets := m.scan()
		m.mu.Lock()
		defer m.mu.Unlock()
		m.targets, m.scanning = targets, false
		m.scannedAt = time.Now()
		if generation != m.generation && !m.cleaning {
			m.scannedAt = time.Time{}
			m.startScanLocked()
		}
	}()
}

func (m *Manager) scan() []target {
	folders, err := m.workFolders()
	if err != nil {
		logger.Warn("storage: cannot find the work folders", "error", err)
	}
	var targets []target
	for _, folder := range folders {
		targets = append(targets, listFolder(folder)...)
	}
	if info, err := os.Lstat(m.opts.LogPath); err == nil && info.Mode().IsRegular() {
		targets = append(targets, target{item: web.StorageDaemonLog, rel: m.opts.LogPath})
	}

	sizes := newSizer()
	next := make(chan int)
	var wg sync.WaitGroup
	for range scanWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				targets[i].bytes = sizes.size(targets[i].path())
			}
		}()
	}
	for i := range targets {
		next <- i
	}
	close(next)
	wg.Wait()
	return targets
}
