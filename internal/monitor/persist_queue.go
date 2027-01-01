package monitor

import (
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
)

type persistTask struct {
	fn        func()
	done      chan struct{}
	logStore  HistoryStore
	logJobID  string
	logStepID string
	logLine   string
}

type batchLogAppender interface {
	AppendStepLogs(jobID, stepID string, lines []string) error
}

const maxPersistQueue = 10000
const maxLogBatchSize = 256
const persistErrLogInterval = 10 * time.Second

func (s *Server) logPersistError(op string, err error) {
	if err == nil {
		return
	}
	now := time.Now()
	s.persistErrMu.Lock()
	if s.persistErrLast == nil {
		s.persistErrLast = make(map[string]time.Time)
	}
	if last, ok := s.persistErrLast[op]; ok && now.Sub(last) < persistErrLogInterval {
		s.persistErrSuppressed++
		s.persistErrMu.Unlock()
		return
	}
	suppressed := s.persistErrSuppressed
	s.persistErrSuppressed = 0
	s.persistErrLast[op] = now
	s.persistErrMu.Unlock()

	if suppressed > 0 {
		logger.Warn("history persistence error", "op", op, "error", err, "suppressedSinceLast", suppressed)
		return
	}
	logger.Warn("history persistence error", "op", op, "error", err)
}

func (s *Server) ensurePersistWorkerLocked() {
	if s.persistCond != nil {
		return
	}
	s.persistCond = sync.NewCond(&s.persistMu)
	s.persistWg.Add(1)
	go s.runPersistWorker()
}

func (s *Server) runPersistWorker() {
	defer s.persistWg.Done()
	for {
		s.persistMu.Lock()
		for len(s.persistQueue) == 0 && !s.persistClosed {
			s.persistCond.Wait()
		}
		if len(s.persistQueue) == 0 && s.persistClosed {
			s.persistMu.Unlock()
			return
		}

		first := s.persistQueue[0]
		s.persistQueue[0] = persistTask{}
		s.persistQueue = s.persistQueue[1:]

		var batchLines []string
		var batchDone []chan struct{}
		if first.logStore != nil && first.logJobID != "" && first.logStepID != "" {
			batchLines = append(batchLines, first.logLine)
			if first.done != nil {
				batchDone = append(batchDone, first.done)
			}
			for len(s.persistQueue) > 0 && len(batchLines) < maxLogBatchSize {
				next := s.persistQueue[0]
				if next.logStore != first.logStore || next.logJobID != first.logJobID || next.logStepID != first.logStepID {
					break
				}
				batchLines = append(batchLines, next.logLine)
				if next.done != nil {
					batchDone = append(batchDone, next.done)
				}
				s.persistQueue[0] = persistTask{}
				s.persistQueue = s.persistQueue[1:]
			}
		}

		if len(s.persistQueue) == 0 && cap(s.persistQueue) > 1024 {
			s.persistQueue = nil
		}
		s.persistCond.Broadcast()
		s.persistMu.Unlock()

		if len(batchLines) > 0 {
			if len(batchLines) > 1 {
				if batcher, ok := first.logStore.(batchLogAppender); ok {
					if err := batcher.AppendStepLogs(first.logJobID, first.logStepID, batchLines); err != nil {
						s.logPersistError("AppendStepLogs", err)
					}
				} else {
					for _, line := range batchLines {
						if err := first.logStore.AppendStepLog(first.logJobID, first.logStepID, line); err != nil {
							s.logPersistError("AppendStepLog", err)
						}
					}
				}
			} else if err := first.logStore.AppendStepLog(first.logJobID, first.logStepID, batchLines[0]); err != nil {
				s.logPersistError("AppendStepLog", err)
			}
			for _, d := range batchDone {
				close(d)
			}
			continue
		}

		if first.fn != nil {
			first.fn()
		}
		if first.done != nil {
			close(first.done)
		}
	}
}

func (s *Server) enqueuePersist(fn func(), wait bool) <-chan struct{} {
	return s.enqueuePersistTask(persistTask{fn: fn}, wait)
}

func (s *Server) enqueuePersistLog(store HistoryStore, jobID, stepID, line string) {
	s.enqueuePersistTask(persistTask{
		logStore:  store,
		logJobID:  jobID,
		logStepID: stepID,
		logLine:   line,
	}, false)
}

func (s *Server) enqueuePersistTask(task persistTask, wait bool) <-chan struct{} {
	s.persistMu.Lock()
	defer s.persistMu.Unlock()

	s.ensurePersistWorkerLocked()

	for len(s.persistQueue) >= maxPersistQueue && !s.persistClosed {
		s.persistCond.Wait()
	}

	if s.persistClosed {
		if task.logStore != nil && task.logJobID != "" && task.logStepID != "" {
			if err := task.logStore.AppendStepLog(task.logJobID, task.logStepID, task.logLine); err != nil {
				s.logPersistError("AppendStepLog", err)
			}
		} else if task.fn != nil {
			task.fn()
		}
		if wait {
			done := make(chan struct{})
			close(done)
			return done
		}
		return nil
	}

	var done chan struct{}
	if wait {
		done = make(chan struct{})
		task.done = done
	}
	s.persistQueue = append(s.persistQueue, task)
	s.persistCond.Signal()
	return done
}
