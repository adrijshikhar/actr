package history

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/adrijshikhar/actr/internal/monitor"
)

type stepStats struct {
	bytes atomic.Int64
	lines atomic.Int64
}

type stepWriter struct {
	file *os.File
	buf  *bufio.Writer
}

func (s *DiskStore) flushStepWriterLocked(key string) error {
	val, ok := s.stepWriters.Load(key)
	if !ok {
		return nil
	}
	sw := val.(*stepWriter)
	return sw.buf.Flush()
}

func (s *DiskStore) closeStepWriterLocked(key string) error {
	val, ok := s.stepWriters.LoadAndDelete(key)
	if !ok {
		return nil
	}
	sw := val.(*stepWriter)
	flushErr := sw.buf.Flush()
	closeErr := sw.file.Close()
	return errors.Join(flushErr, closeErr)
}

// acquireStepLock returns and locks the active per-step RWMutex for key.
// It retries if the lock was deleted from s.stepLocks while waiting.
func (s *DiskStore) acquireStepLock(key string) *sync.RWMutex {
	for {
		val, _ := s.stepLocks.LoadOrStore(key, &sync.RWMutex{})
		lock := val.(*sync.RWMutex)
		lock.Lock()
		if cur, ok := s.stepLocks.Load(key); ok && cur == lock {
			return lock
		}
		lock.Unlock()
	}
}

// AppendStepLog appends a log line to <baseDir>/<jobID>/steps/<stepID>.log, ensuring parent directory
// exists, line has newline termination, and step metadata statistics (LogBytes, LogLines) are updated
// in memory without blocking disk fsync.
func (s *DiskStore) AppendStepLog(jobID, stepID, line string) error {
	logPath, err := s.stepLogPath(jobID, stepID)
	if err != nil {
		return fmt.Errorf("invalid job or step ID: %w", err)
	}

	lineCount := strings.Count(line, "\n")
	if !strings.HasSuffix(line, "\n") {
		line += "\n"
		lineCount++
	}
	if lineCount == 0 {
		lineCount = 1
	}
	byteCount := int64(len(line))

	key := jobID + "/" + stepID
	lock := s.acquireStepLock(key)
	defer lock.Unlock()

	var sw *stepWriter
	if val, ok := s.stepWriters.Load(key); ok {
		sw = val.(*stepWriter)
	} else {
		stepsDir := filepath.Dir(logPath)
		if err := os.MkdirAll(stepsDir, 0700); err != nil {
			return fmt.Errorf("failed to create steps directory %s: %w", stepsDir, err)
		}

		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return fmt.Errorf("failed to open step log file %s: %w", logPath, err)
		}
		sw = &stepWriter{
			file: f,
			buf:  bufio.NewWriterSize(f, 32*1024),
		}
		s.stepWriters.Store(key, sw)
	}

	if _, err := sw.buf.WriteString(line); err != nil {
		_ = s.closeStepWriterLocked(key)
		return fmt.Errorf("failed to write to step log file %s: %w", logPath, err)
	}
	if err := sw.buf.Flush(); err != nil {
		_ = s.closeStepWriterLocked(key)
		return fmt.Errorf("failed to flush step log file %s: %w", logPath, err)
	}
	// In-memory tracking of step line counts and byte counts during streaming
	val, _ := s.stepStats.LoadOrStore(key, &stepStats{})
	stat := val.(*stepStats)
	stat.bytes.Add(byteCount)
	stat.lines.Add(int64(lineCount))

	return nil
}

// FinishStep finalizes an individual step in meta.json with the provided conclusion,
// exit code, and finish timestamp, flushes accumulated in-memory log statistics,
// and cleans up step locks and stats.
func (s *DiskStore) FinishStep(jobID, stepID, conclusion string, exitCode int, finishedAt time.Time, startedAt ...time.Time) error {
	if jobID == "" {
		return errors.New("empty job ID")
	}
	if stepID == "" {
		return errors.New("empty step ID")
	}

	runDir, err := s.runDir(jobID)
	if err != nil {
		return fmt.Errorf("invalid job ID %q: %w", jobID, err)
	}
	cleanStepID, err := sanitizeID(stepID)
	if err != nil {
		return fmt.Errorf("invalid step ID %q: %w", stepID, err)
	}

	key := jobID + "/" + cleanStepID

	s.mu.Lock()
	defer s.mu.Unlock()

	// Acquire stepLock after s.mu to maintain consistent lock order (s.mu -> stepLock)
	// and ensure any in-flight append completes before flushing stats and deleting the lock.
	lock := s.acquireStepLock(key)
	defer func() {
		_ = s.closeStepWriterLocked(key)
		s.stepLocks.Delete(key)
		lock.Unlock()
	}()

	metaPath := filepath.Join(runDir, "meta.json")
	data, err := os.ReadFile(metaPath)
	if err != nil {
		return fmt.Errorf("failed to read run metadata for job %s: %w", jobID, err)
	}

	var meta RunMetadata
	if err := json.Unmarshal(data, &meta); err != nil {
		return fmt.Errorf("failed to unmarshal run metadata for job %s: %w", jobID, err)
	}

	var target *StepMetadata
	for _, st := range meta.Steps {
		if st != nil && st.ID == cleanStepID {
			target = st
			break
		}
	}

	if target == nil {
		target = &StepMetadata{
			ID:     cleanStepID,
			Name:   cleanStepID,
			Number: len(meta.Steps) + 1,
		}
		meta.Steps = append(meta.Steps, target)
	}

	status := monitor.StepStatus(conclusion)
	if status == "" {
		if exitCode != 0 {
			status = monitor.StatusFailed
		} else {
			status = monitor.StatusSuccess
		}
	}
	target.Status = status
	target.ExitCode = exitCode

	if len(startedAt) > 0 && !startedAt[0].IsZero() && target.StartedAt.IsZero() {
		target.StartedAt = startedAt[0]
	}

	if finishedAt.IsZero() {
		finishedAt = time.Now().UTC()
	}
	target.EndedAt = finishedAt
	if !target.StartedAt.IsZero() {
		dur := int64(target.EndedAt.Sub(target.StartedAt).Seconds())
		if dur < 0 {
			dur = 0
		}
		target.DurationSec = dur
	}

	// Flush accumulated in-memory stats
	if val, ok := s.stepStats.LoadAndDelete(key); ok {
		stat := val.(*stepStats)
		target.LogBytes += stat.bytes.Load()
		target.LogLines += int(stat.lines.Load())
	}

	if err := writeJSONAtomic(metaPath, &meta); err != nil {
		return fmt.Errorf("failed to update run metadata for job %s: %w", jobID, err)
	}

	return nil
}

// GetStepLogs returns all lines from <baseDir>/<jobID>/steps/<stepID>.log preserving ANSI escape sequences.
// If the step log file does not exist, an empty slice and nil error are returned.
func (s *DiskStore) GetStepLogs(jobID, stepID string) ([]string, error) {
	return s.GetStepLogsTail(jobID, stepID, 0)
}

// GetStepLogsTail returns up to the last maxLines lines from <baseDir>/<jobID>/steps/<stepID>.log.
// When maxLines <= 0, all lines are returned.
func (s *DiskStore) GetStepLogsTail(jobID, stepID string, maxLines int) ([]string, error) {
	logPath, err := s.stepLogPath(jobID, stepID)
	if err != nil {
		return nil, fmt.Errorf("invalid job or step ID: %w", err)
	}

	key := jobID + "/" + stepID
	lock := s.acquireStepLock(key)
	defer lock.Unlock()

	if err := s.flushStepWriterLocked(key); err != nil {
		return nil, fmt.Errorf("failed to flush step log writer %s: %w", key, err)
	}

	f, err := os.Open(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, fmt.Errorf("failed to open step log file %s: %w", logPath, err)
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	buf := make([]byte, 64*1024)
	scanner.Buffer(buf, 10*1024*1024)
	if maxLines <= 0 {
		lines := make([]string, 0)
		for scanner.Scan() {
			lines = append(lines, scanner.Text())
		}
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("failed to scan step log file %s: %w", logPath, err)
		}
		return lines, nil
	}

	ring := make([]string, maxLines)
	count := 0
	head := 0
	for scanner.Scan() {
		ring[head] = scanner.Text()
		head = (head + 1) % maxLines
		count++
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to scan step log file %s: %w", logPath, err)
	}
	if count == 0 {
		return []string{}, nil
	}
	if count < maxLines {
		return ring[:count], nil
	}
	out := make([]string, maxLines)
	copy(out, ring[head:])
	copy(out[maxLines-head:], ring[:head])
	return out, nil
}

// GetStepLogsRange returns a bounded slice of lines from <baseDir>/<jobID>/steps/<stepID>.log
// starting at offset (0-indexed) along with the total line count for that step.
func (s *DiskStore) GetStepLogsRange(jobID, stepID string, offset, limit int) ([]string, int, error) {
	if offset < 0 {
		offset = 0
	}
	logPath, err := s.stepLogPath(jobID, stepID)
	if err != nil {
		return nil, 0, fmt.Errorf("invalid job or step ID: %w", err)
	}

	key := jobID + "/" + stepID
	lock := s.acquireStepLock(key)
	defer lock.Unlock()

	if err := s.flushStepWriterLocked(key); err != nil {
		return nil, 0, fmt.Errorf("failed to flush step log writer %s: %w", key, err)
	}

	f, err := os.Open(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, 0, nil
		}
		return nil, 0, fmt.Errorf("failed to open step log file %s: %w", logPath, err)
	}
	defer func() { _ = f.Close() }()

	scanner := bufio.NewScanner(f)
	buf := make([]byte, 64*1024)
	scanner.Buffer(buf, 10*1024*1024)
	lines := make([]string, 0)
	total := 0
	for scanner.Scan() {
		if total >= offset && (limit <= 0 || len(lines) < limit) {
			lines = append(lines, scanner.Text())
		}
		total++
	}
	if err := scanner.Err(); err != nil {
		return nil, 0, fmt.Errorf("failed to scan step log file %s: %w", logPath, err)
	}
	return lines, total, nil
}

// GetStepLogReader returns a readable stream for <baseDir>/<jobID>/steps/<stepID>.log.
// The caller is responsible for closing the returned reader.
func (s *DiskStore) GetStepLogReader(jobID, stepID string) (io.ReadCloser, error) {
	logPath, err := s.stepLogPath(jobID, stepID)
	if err != nil {
		return nil, fmt.Errorf("invalid job or step ID: %w", err)
	}

	key := jobID + "/" + stepID
	lock := s.acquireStepLock(key)
	flushErr := s.flushStepWriterLocked(key)
	f, openErr := os.Open(logPath)
	lock.Unlock()
	if flushErr != nil {
		if f != nil {
			_ = f.Close()
		}
		return nil, fmt.Errorf("failed to flush step log writer %s: %w", key, flushErr)
	}
	if openErr != nil {
		return nil, openErr
	}
	return f, nil
}
