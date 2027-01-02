package daemonlog

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// DefaultScanLimit bounds the bytes that one request or one stream poll reads.
const DefaultScanLimit = 64 << 20

// Query selects entries. Before and After are entry IDs, 0 for none.
type Query struct {
	Before, After int64
	Level, Search string
	Limit         int
	Mask          func(string) string
	ScanLimit     int64
}

// Page holds entries in file order. Cursor is where the stream goes on. Next is set when the scan
// limit was reached: it replaces the outer entry ID as the next before or after.
type Page struct {
	Events  []Entry `json:"events"`
	HasMore bool    `json:"has_more"`
	Cursor  int64   `json:"cursor"`
	Next    int64   `json:"next,omitempty"`
	Reset   bool    `json:"reset,omitempty"`
}

func (q Query) match(id int64, raw []byte) (Entry, bool) {
	entry, ok := parseLine(raw, q.Mask)
	if !ok || (q.Level != "" && entry.Level != q.Level) {
		return Entry{}, false
	}
	if q.Search != "" && !strings.Contains(strings.ToLower(entry.Message+" "+entry.Fields), strings.ToLower(q.Search)) {
		return Entry{}, false
	}
	entry.ID = id
	return entry, true
}

// open returns a nil file without an error when there is no log yet.
func open(path string) (*os.File, os.FileInfo, error) {
	file, err := os.Open(path) // #nosec G304 -- the path comes from the server configuration
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		return nil, nil, err
	}
	return file, info, nil
}

// Read returns one page. A position that no longer fits the file gives the newest page with Reset.
func Read(ctx context.Context, path string, q Query) (Page, error) {
	page := Page{Events: []Entry{}, Cursor: 1}
	file, info, err := open(path)
	if err != nil || file == nil {
		page.Reset = err == nil && (q.Before > 0 || q.After > 0)
		return page, err
	}
	defer func() { _ = file.Close() }()
	end, err := lastLineEnd(ctx, file, info.Size())
	if err != nil {
		return page, err
	}
	page.Cursor = end + 1
	if at := max(q.Before, q.After); at > 0 && !isLineStart(file, at-1, end) {
		q.Before, q.After, page.Reset = 0, 0, true
	}
	if q.ScanLimit <= 0 {
		q.ScanLimit = DefaultScanLimit
	}
	if q.After > 0 {
		err = scanForward(ctx, file, q.After-1, end, page.collect(q, q.After-1, end))
		return page, err
	}
	if q.Before > 0 {
		end = q.Before - 1
	}
	err = scanBackward(ctx, file, end, page.collect(q, end, 0))
	slices.Reverse(page.Events)
	return page, err
}

// collect fills the page while a scan goes from the position "from" towards "last".
func (p *Page) collect(q Query, from, last int64) visitor {
	return func(start, next int64, raw []byte) bool {
		if q.After > 0 && start == from {
			return true // the line of the cursor itself
		}
		if entry, ok := q.match(start+1, raw); ok {
			if len(p.Events) == q.Limit {
				p.HasMore = true
				return false
			}
			p.Events = append(p.Events, entry)
		}
		scanned, done := from-start, start == last
		if q.After > 0 {
			scanned, done = next-from, next == last
		}
		if scanned >= q.ScanLimit && !done {
			p.HasMore, p.Next = true, start+1
			return false
		}
		return true
	}
}
