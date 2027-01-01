package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/adrijshikhar/actr/internal/monitor"
)

// Prune enforces LRU retention limits across stored workflow runs.
// Active runs ("running" or "queued") are never pruned.
// If maxRuns > 0 and the number of completed runs exceeds maxRuns, oldest completed runs are pruned.
// If maxDiskBytes > 0 and the total disk usage of run folders exceeds maxDiskBytes,
// oldest completed runs are pruned one-by-one until total usage is <= 90% of maxDiskBytes.
// Updated index.json is written atomically.
func (s *DiskStore) Prune(maxRuns int, maxDiskBytes ...int64) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	catalog, err := s.loadIndexLocked()
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, fmt.Errorf("failed to load index catalog: %w", err)
	}

	if len(catalog.Runs) == 0 {
		return 0, nil
	}

	s.sortRuns(catalog.Runs)

	// Partition runs by status: active runs vs completed runs.
	// Active runs (running, queued) must never be pruned.
	var activeRuns []*RunSummary
	var completedRuns []*RunSummary
	for _, r := range catalog.Runs {
		if r == nil {
			continue
		}
		if r.Status == monitor.StatusRunning || r.Status == monitor.StatusQueued {
			activeRuns = append(activeRuns, r)
		} else {
			completedRuns = append(completedRuns, r)
		}
	}

	prunedCount := 0
	var pruneErrs []error

	// 1. Count pruning: remove oldest completed runs beyond maxRuns limit
	if maxRuns > 0 && len(completedRuns) > maxRuns {
		toPrune := completedRuns[maxRuns:]
		retained := make([]*RunSummary, 0, len(completedRuns))
		retained = append(retained, completedRuns[:maxRuns]...)
		for _, run := range toPrune {
			if run == nil || strings.TrimSpace(run.ID) == "" {
				continue
			}
			runDir, err := s.runDir(run.ID)
			if err != nil {
				retained = append(retained, run)
				pruneErrs = append(pruneErrs, fmt.Errorf("resolve pruned run %s: %w", run.ID, err))
				continue
			}
			if err := os.RemoveAll(runDir); err != nil {
				retained = append(retained, run)
				pruneErrs = append(pruneErrs, fmt.Errorf("remove pruned run %s: %w", run.ID, err))
				continue
			}
			prunedCount++
		}
		completedRuns = retained
	}

	// 2. Disk size pruning: prune oldest completed runs until total usage is <= 90% of maxDiskBytes
	var diskLimit int64
	if len(maxDiskBytes) > 0 {
		diskLimit = maxDiskBytes[0]
	}
	if diskLimit > 0 {
		runSizes := make(map[string]int64)
		var totalSize int64

		allRuns := make([]*RunSummary, 0, len(activeRuns)+len(completedRuns))
		allRuns = append(allRuns, activeRuns...)
		allRuns = append(allRuns, completedRuns...)

		// Calculate size of all valid runs (both active and completed)
		for _, r := range allRuns {
			if r == nil || strings.TrimSpace(r.ID) == "" {
				continue
			}
			runDir, err := s.runDir(r.ID)
			if err != nil {
				continue
			}
			sz, err := dirSize(runDir)
			if err != nil {
				pruneErrs = append(pruneErrs, fmt.Errorf("calculate size for run %s: %w", r.ID, err))
				continue
			}
			runSizes[r.ID] = sz
			totalSize += sz
		}

		if totalSize > diskLimit {
			threshold := int64(float64(diskLimit) * 0.90)
			for i := len(completedRuns) - 1; i >= 0 && totalSize > threshold; i-- {
				oldest := completedRuns[i]
				if oldest == nil || strings.TrimSpace(oldest.ID) == "" {
					completedRuns = append(completedRuns[:i], completedRuns[i+1:]...)
					continue
				}
				runDir, err := s.runDir(oldest.ID)
				if err != nil {
					pruneErrs = append(pruneErrs, fmt.Errorf("resolve pruned run %s: %w", oldest.ID, err))
					continue
				}
				if err := os.RemoveAll(runDir); err != nil {
					pruneErrs = append(pruneErrs, fmt.Errorf("remove pruned run %s: %w", oldest.ID, err))
					continue
				}
				completedRuns = append(completedRuns[:i], completedRuns[i+1:]...)
				totalSize -= runSizes[oldest.ID]
				prunedCount++
			}
		}
	}

	if prunedCount > 0 || len(catalog.Runs) != len(activeRuns)+len(completedRuns) {
		newRuns := make([]*RunSummary, 0, len(activeRuns)+len(completedRuns))
		newRuns = append(newRuns, activeRuns...)
		newRuns = append(newRuns, completedRuns...)
		catalog.Runs = newRuns
		s.sortRuns(catalog.Runs)
		catalog.UpdatedAt = time.Now().UTC()
		indexPath := filepath.Join(s.baseDir, "index.json")
		if err := writeJSONAtomic(indexPath, catalog); err != nil {
			return prunedCount, fmt.Errorf("failed to save index catalog after pruning: %w", err)
		}
	}

	if len(pruneErrs) > 0 {
		return prunedCount, errors.Join(pruneErrs...)
	}

	return prunedCount, nil
}

// RecoverInterruptedRuns scans index.json for any abandoned runs in "running" status
// (e.g. from SIGKILL or system crash) and transitions them to "interrupted", setting
// ended_at and updating their meta.json if present.
func (s *DiskStore) RecoverInterruptedRuns() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	catalog, err := s.loadIndexLocked()
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		if errors.Is(err, ErrCorruptedIndex) {
			indexPath := filepath.Join(s.baseDir, "index.json")
			if bErr := s.backupCorruptIndex(indexPath); bErr != nil {
				return 0, fmt.Errorf("failed to backup corrupt index catalog: %w", bErr)
			}
			catalog = &IndexCatalog{Version: 1, Runs: []*RunSummary{}}
			if wErr := writeJSONAtomic(indexPath, catalog); wErr != nil {
				return 0, fmt.Errorf("failed to reset corrupt index catalog: %w", wErr)
			}
			return 0, nil
		}
		return 0, fmt.Errorf("failed to load index catalog: %w", err)
	}

	if len(catalog.Runs) == 0 {
		return 0, nil
	}

	now := time.Now().UTC()
	recoveredCount := 0
	var recoverErrs []error

	cleanedRuns := make([]*RunSummary, 0, len(catalog.Runs))
	for _, run := range catalog.Runs {
		if run == nil || strings.TrimSpace(run.ID) == "" {
			continue
		}
		cleanedRuns = append(cleanedRuns, run)
		if run.Status == monitor.StatusRunning || run.Status == monitor.StatusQueued {
			run.Status = StatusInterrupted
			run.EndedAt = now
			if !run.StartedAt.IsZero() {
				dur := int64(now.Sub(run.StartedAt).Seconds())
				if dur < 0 {
					dur = 0
				}
				run.DurationSec = dur
			}
			recoveredCount++

			runDir, err := s.runDir(run.ID)
			if err != nil {
				continue
			}

			metaPath := filepath.Join(runDir, "meta.json")
			data, err := os.ReadFile(metaPath)
			if err == nil {
				var meta RunMetadata
				if err := json.Unmarshal(data, &meta); err == nil {
					meta.Status = StatusInterrupted
					meta.EndedAt = now
					meta.DurationSec = run.DurationSec
					for _, step := range meta.Steps {
						if step != nil && (step.Status == monitor.StatusRunning || step.Status == monitor.StatusQueued) {
							step.Status = StatusInterrupted
							step.EndedAt = now
							if !step.StartedAt.IsZero() {
								sDur := int64(now.Sub(step.StartedAt).Seconds())
								if sDur < 0 {
									sDur = 0
								}
								step.DurationSec = sDur
							}
						}
					}
					if wErr := writeJSONAtomic(metaPath, &meta); wErr != nil {
						recoverErrs = append(recoverErrs, fmt.Errorf("update recovered meta.json for run %s: %w", run.ID, wErr))
					}
				}
			}
		}
	}

	needsSave := recoveredCount > 0 || len(cleanedRuns) != len(catalog.Runs)
	if len(cleanedRuns) != len(catalog.Runs) {
		catalog.Runs = cleanedRuns
	}

	if needsSave {
		catalog.UpdatedAt = now
		indexPath := filepath.Join(s.baseDir, "index.json")
		if err := writeJSONAtomic(indexPath, catalog); err != nil {
			recoverErrs = append(recoverErrs, fmt.Errorf("failed to save index catalog after recovery: %w", err))
		}
	}

	if len(recoverErrs) > 0 {
		return recoveredCount, errors.Join(recoverErrs...)
	}

	return recoveredCount, nil
}

// dirSize computes the total byte size of regular files under path.
func dirSize(path string) (int64, error) {
	var total int64
	err := filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	return total, nil
}
