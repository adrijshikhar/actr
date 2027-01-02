package daemonlog

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
)

const (
	blockSize = 64 << 10
	maxLine   = 64 << 10
)

// visitor gets a complete line, where it starts and where the next one starts. False stops the scan.
type visitor func(start, next int64, raw []byte) bool

// joinHead puts head before tail and keeps at most maxLine bytes of the start of the line.
func joinHead(head, tail []byte, cut bool) ([]byte, bool) {
	line := append(append(make([]byte, 0, len(head)+len(tail)), head...), tail...)
	if len(line) > maxLine {
		return line[:maxLine], true
	}
	return line, cut
}

// cutLine drops the last word of a cut line, which could be a part of a secret that no pattern knows.
func cutLine(line []byte, cut bool) []byte {
	if !cut {
		return line
	}
	if space := bytes.LastIndexByte(line, ' '); space > len(line)-4096 {
		line = line[:space+1]
	}
	n := min(len(line), maxLine-len("…"))
	return append(line[:n:n], "…"...)
}

// scanBackward visits the lines before end, newest first. end must be a line boundary.
func scanBackward(ctx context.Context, file *os.File, end int64, visit visitor) error {
	if end <= 0 {
		return nil
	}
	block := make([]byte, blockSize)
	var tail []byte
	cut := false
	next := end
	for pos := end - 1; pos > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		size := min(int64(len(block)), pos)
		pos -= size
		if _, err := file.ReadAt(block[:size], pos); err != nil {
			return err
		}
		high := int(size)
		for i := bytes.LastIndexByte(block[:high], '\n'); i >= 0; i = bytes.LastIndexByte(block[:high], '\n') {
			line := block[i+1 : high]
			if len(tail) > 0 || len(line) > maxLine {
				line, cut = joinHead(line, tail, cut)
			}
			start := pos + int64(i) + 1
			if !visit(start, next, cutLine(line, cut)) {
				return nil
			}
			next, high, tail, cut = start, i, nil, false
		}
		tail, cut = joinHead(block[:high], tail, cut)
	}
	visit(0, next, cutLine(tail, cut))
	return ctx.Err()
}

// scanForward visits the complete lines from start (a line boundary). A half-written line is left out.
func scanForward(ctx context.Context, file *os.File, start, size int64, visit visitor) error {
	reader := bufio.NewReaderSize(io.NewSectionReader(file, start, max(size-start, 0)), blockSize)
	var line []byte
	cut := false
	next := start
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		part, err := reader.ReadSlice('\n')
		next += int64(len(part))
		keep := min(len(part), maxLine+1-len(line))
		line = append(line, part[:keep]...)
		cut = cut || keep < len(part)
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return err
		}
		line = bytes.TrimSuffix(line, []byte("\n"))
		if len(line) > maxLine {
			line, cut = line[:maxLine], true
		}
		if !visit(start, next, cutLine(line, cut)) {
			return nil
		}
		start, line, cut = next, line[:0], false
	}
}

// lastLineEnd is the position after the last newline, 0 when there is none.
func lastLineEnd(ctx context.Context, file *os.File, size int64) (int64, error) {
	block := make([]byte, blockSize)
	for pos := size; pos > 0; {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		n := min(int64(len(block)), pos)
		pos -= n
		if _, err := file.ReadAt(block[:n], pos); err != nil {
			return 0, err
		}
		if i := bytes.LastIndexByte(block[:n], '\n'); i >= 0 {
			return pos + int64(i) + 1, nil
		}
	}
	return 0, nil
}

// isLineStart is false for a position that a truncation or a new file has made stale.
func isLineStart(file *os.File, pos, size int64) bool {
	if pos == 0 {
		return true
	}
	if pos < 0 || pos > size {
		return false
	}
	var previous [1]byte
	_, err := file.ReadAt(previous[:], pos-1)
	return err == nil && previous[0] == '\n'
}
