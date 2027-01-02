// Package storage measures and deletes the files that actr leaves on this computer.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
)

const maxScanAge = 5 * time.Minute

var allItems = []web.StorageItemID{
	web.StorageJobFolders, web.StorageActions, web.StorageTools, web.StorageBuildCaches, web.StorageDaemonLog,
}

// Options are the parts of the computer that the manager looks at.
type Options struct {
	ConfigDir string
	LogPath   string // the daemon log; empty when there is none
	HomeDir   string // never a work folder, and neither is a parent of it
	Snapshot  func(ctx context.Context) (*monitor.Snapshot, error)
	// DaemonLocked reports whether a daemon holds daemon.lock.
	DaemonLocked func() (bool, error)
	// CacheSize and CleanCaches reach the build caches, whose package imports this one.
	CacheSize func(ctx context.Context) (int64, error)
	// CleanCaches returns web.ErrStorageJobsRunning when a job keeps it from starting.
	CleanCaches func(ctx context.Context) (freed int64, failed int, err error)
}

// Manager implements web.StorageManager.
type Manager struct {
	opts Options

	mu         sync.Mutex
	wg         sync.WaitGroup
	targets    []target
	cacheBytes int64
	scannedAt  time.Time
	scanning   bool
	cleaning   bool
	// generation counts clean-ups: a scan that overlapped one is stale.
	generation int
	cleanUp    *web.StorageCleanUp
}

var _ web.StorageManager = (*Manager)(nil)

// New returns a manager; nothing is read until it is asked.
func New(opts Options) *Manager { return &Manager{opts: opts} }

// Wait blocks until the background scan and clean-up have ended.
func (m *Manager) Wait() { m.wg.Wait() }

// Status returns the last known sizes and starts a scan when they are old. It never waits for one.
func (m *Manager) Status(ctx context.Context) (web.StorageStatus, error) {
	jobs, jobsErr := m.runningJobs(ctx)
	separate := m.separateCaches()

	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.cleaning && time.Since(m.scannedAt) > maxScanAge {
		m.startScanLocked()
	}
	status := web.StorageStatus{State: "ready", JobsRunning: len(jobs), SeparateCaches: separate}
	if m.scanning {
		status.State = "scanning"
	}
	if !m.scannedAt.IsZero() {
		at := m.scannedAt
		status.ScannedAt = &at
	}
	sizes := make(map[web.StorageItemID]int64, len(allItems))
	running := protect(jobs)
	sizes[web.StorageBuildCaches] = m.cacheBytes
	status.TotalBytes = m.cacheBytes
	for _, t := range m.targets {
		status.TotalBytes += t.bytes
		if t.item == web.StorageJobFolders && running.has(t.name()) {
			continue
		}
		sizes[t.item] += t.bytes
	}
	for _, id := range allItems {
		status.Items = append(status.Items, web.StorageItem{ID: id, Bytes: sizes[id], Blocked: blocked(id, jobs, jobsErr)})
	}
	if m.cleanUp != nil {
		c := *m.cleanUp
		c.Items = slices.Clone(c.Items)
		status.CleanUp = &c
	}
	return status, nil
}

// separateCaches is nil when the config file cannot be read.
func (m *Manager) separateCaches() *bool {
	caches, err := config.LoadCacheConfig(m.opts.ConfigDir)
	if err != nil {
		logger.Debug("storage: cannot read the cache settings", "error", err)
		return nil
	}
	return &caches.Isolate
}

// SetSeparateCaches writes the setting; jobs read it when they start.
func (m *Manager) SetSeparateCaches(_ context.Context, on bool) error {
	if err := config.SaveCacheIsolation(m.opts.ConfigDir, on); err != nil {
		return fmt.Errorf("save separate caches: %w", err)
	}
	return nil
}

// stillThere drops what a clean-up deleted, so that the sizes are right before the next scan ends.
func stillThere(targets []target) []target {
	var left []target
	for _, t := range targets {
		info, err := os.Lstat(t.path())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil && t.item == web.StorageDaemonLog {
			t.bytes, _, _ = diskUsage(info)
		}
		left = append(left, t)
	}
	return left
}

func blocked(id web.StorageItemID, jobs []*monitor.JobInfo, jobsErr error) string {
	switch {
	case id == web.StorageDaemonLog:
		return ""
	case jobsErr != nil:
		return "daemon_unknown"
	case len(jobs) > 0 && id != web.StorageJobFolders:
		return "jobs_running"
	}
	return ""
}

// CleanUp checks that the items can be deleted now and deletes them in the background.
func (m *Manager) CleanUp(ctx context.Context, items []web.StorageItemID) error {
	if len(items) == 0 {
		return web.ErrStorageItem
	}
	for _, id := range items {
		if !slices.Contains(allItems, id) {
			return web.ErrStorageItem
		}
	}
	// The order of the constants, without doubles.
	wanted := slices.DeleteFunc(slices.Clone(allItems), func(id web.StorageItemID) bool { return !slices.Contains(items, id) })
	jobs, jobsErr := m.runningJobs(ctx)
	for _, id := range wanted {
		switch blocked(id, jobs, jobsErr) {
		case "daemon_unknown":
			return web.ErrStorageDaemonUnknown
		case "jobs_running":
			return web.ErrStorageJobsRunning
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cleaning {
		return web.ErrStorageBusy
	}
	m.cleaning = true
	m.cleanUp = &web.StorageCleanUp{State: "running", Items: wanted}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		// The request ends long before the deleting does.
		result := m.runCleanUp(context.WithoutCancel(ctx), wanted)
		m.mu.Lock()
		defer m.mu.Unlock()
		now := time.Now()
		result.FinishedAt = &now
		m.cleanUp, m.cleaning = &result, false
		m.targets = stillThere(m.targets)
		m.generation++
		m.scannedAt = time.Time{}
		m.startScanLocked()
	}()
	return nil
}
