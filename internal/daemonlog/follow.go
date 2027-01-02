package daemonlog

import (
	"context"
	"os"
)

const streamBatch = 500

// Change is a new entry and the cursor that resumes after it.
type Change struct {
	Entry
	Cursor int64
}

// Follower reads new lines by polling. It holds no file open between polls.
type Follower struct {
	path  string
	query Query
	pos   int64
	info  os.FileInfo
}

// Follow starts at cursor, or at the end of the file when cursor is negative or stale (reset).
func Follow(ctx context.Context, path string, cursor int64, q Query) (*Follower, bool, error) {
	if q.ScanLimit <= 0 {
		q.ScanLimit = DefaultScanLimit
	}
	follower := &Follower{path: path, query: q}
	file, info, err := open(path)
	if err != nil || file == nil {
		return follower, err == nil && cursor > 1, err
	}
	defer func() { _ = file.Close() }()
	follower.info = info
	if cursor > 0 && isLineStart(file, cursor-1, info.Size()) {
		follower.pos = cursor - 1
		return follower, false, nil
	}
	follower.pos, err = lastLineEnd(ctx, file, info.Size())
	return follower, cursor >= 0, err
}

// Cursor is the position that the follower has reached.
func (f *Follower) Cursor() int64 { return f.pos + 1 }

// Poll returns the new entries. reset means that the file was emptied or replaced and the follower
// started again at its beginning; more means that another poll has something to read right away.
func (f *Follower) Poll(ctx context.Context) (changes []Change, reset, more bool, err error) {
	file, info, err := open(f.path)
	if err != nil {
		return nil, false, false, err
	}
	if file == nil {
		reset = f.pos > 0
		f.pos, f.info = 0, nil
		return nil, reset, false, nil
	}
	defer func() { _ = file.Close() }()
	// shortcut: a file emptied and refilled past pos within one poll, with a newline just before
	// pos, is not noticed; compare the last line's bytes if that ever happens.
	if (f.info != nil && !os.SameFile(f.info, info)) || !isLineStart(file, f.pos, info.Size()) {
		f.pos, reset = 0, true
	}
	f.info = info
	from := f.pos
	err = scanForward(ctx, file, from, info.Size(), func(start, next int64, raw []byte) bool {
		f.pos = next
		if entry, ok := f.query.match(start+1, raw); ok {
			changes = append(changes, Change{Entry: entry, Cursor: next + 1})
		}
		more = len(changes) == streamBatch || next-from >= f.query.ScanLimit
		return !more
	})
	return changes, reset, more, err
}
