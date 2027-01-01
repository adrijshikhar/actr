package monitor

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/logger"
	"github.com/stretchr/testify/assert"
)

type syncLogBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncLogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncLogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (b *syncLogBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

func TestServer_LogPersistErrorRateLimiting(t *testing.T) {
	var buf syncLogBuffer
	logger.Init(false, &buf)
	t.Cleanup(func() { logger.Init(false, os.Stderr) })

	s := NewServer(testSocketPath(t), "persist-err-runner")

	// nil error is ignored
	s.logPersistError("AppendStepLog", nil)
	assert.Empty(t, buf.String())

	// First error for an op is logged immediately without suppressedSinceLast
	s.logPersistError("AppendStepLog", errors.New("disk full"))
	out := buf.String()
	assert.Contains(t, out, "history persistence error")
	assert.Contains(t, out, "op=AppendStepLog")
	assert.NotContains(t, out, "suppressedSinceLast")
	buf.Reset()

	// Subsequent errors for the same op within persistErrLogInterval are suppressed
	s.logPersistError("AppendStepLog", errors.New("disk full 2"))
	s.logPersistError("AppendStepLog", errors.New("disk full 3"))
	assert.Empty(t, buf.String())

	s.persistErrMu.Lock()
	assert.Equal(t, 2, s.persistErrSuppressed)
	s.persistErrMu.Unlock()

	// A distinct op is still logged immediately
	s.logPersistError("FinishRun", errors.New("db locked"))
	out = buf.String()
	assert.Contains(t, out, "op=FinishRun")
	assert.Contains(t, out, "suppressedSinceLast=2")
	buf.Reset()

	// Suppressed counter was reset; next suppressed burst accumulates fresh count
	s.logPersistError("AppendStepLog", errors.New("disk full 4"))
	assert.Empty(t, buf.String())

	s.persistErrMu.Lock()
	s.persistErrLast["AppendStepLog"] = time.Now().Add(-persistErrLogInterval - time.Second)
	s.persistErrMu.Unlock()

	s.logPersistError("AppendStepLog", errors.New("disk full 5"))
	out = buf.String()
	assert.Contains(t, out, "op=AppendStepLog")
	assert.Contains(t, out, "suppressedSinceLast=1")
	buf.Reset()

	// After interval expires with 0 suppressed errors, suppressedSinceLast is omitted
	s.persistErrMu.Lock()
	s.persistErrLast["AppendStepLog"] = time.Now().Add(-persistErrLogInterval - time.Second)
	s.persistErrMu.Unlock()

	s.logPersistError("AppendStepLog", errors.New("disk full 6"))
	out = buf.String()
	assert.Equal(t, 1, strings.Count(out, "history persistence error"))
	assert.NotContains(t, out, "suppressedSinceLast")
}
