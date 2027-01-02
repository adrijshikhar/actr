package tui

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"github.com/atotto/clipboard"
	tea "github.com/charmbracelet/bubbletea"
)

// Clipboard defines the capability to copy text to the system clipboard.
type Clipboard interface {
	Copy(text string) error
}

// SystemClipboard implements Clipboard with a local clipboard tool or OSC 52.
type SystemClipboard struct{}

// Copy sends text to the system clipboard.
func (s SystemClipboard) Copy(text string) error {
	return CopyText(text)
}

// DefaultClipboard is the default Clipboard implementation.
var DefaultClipboard Clipboard = SystemClipboard{}

// lockedFile is a file whose writes do not interleave; it stays a term.File through embedding.
type lockedFile struct {
	*os.File
	sync.Mutex
}

// Write writes p while holding the lock.
func (f *lockedFile) Write(p []byte) (int, error) {
	f.Lock()
	defer f.Unlock()
	return f.File.Write(p)
}

// WriteString is needed because io.WriteString would otherwise reach os.File around the lock.
func (f *lockedFile) WriteString(s string) (int, error) {
	f.Lock()
	defer f.Unlock()
	return f.File.WriteString(s)
}

// Output is the terminal shared by the renderer and OSC 52, so a copy never lands inside a frame.
var Output = &lockedFile{File: os.Stdout}

var (
	clipboardMu         sync.Mutex
	clipboardWriter     io.Writer = Output
	execCommand                   = exec.Command
	writeLocalClipboard           = clipboard.WriteAll
	currentGOOS                   = runtime.GOOS
)

// CopyText copies text with a local clipboard tool, or else with an OSC 52 escape sequence.
func CopyText(text string) error {
	_, err := copyText(text)
	return err
}

// copyText also reports whether the text went to the terminal, which never confirms it.
func copyText(text string) (viaTerminal bool, err error) {
	var localErr error
	// Over SSH a local tool would fill the clipboard of the wrong computer.
	if os.Getenv("SSH_CONNECTION") == "" && os.Getenv("SSH_TTY") == "" {
		switch {
		case currentGOOS == "darwin":
			cmd := execCommand("pbcopy")
			cmd.Stdin = strings.NewReader(text)
			if localErr = cmd.Run(); localErr == nil {
				return false, nil
			}
		// The Termux clipboard tool hangs without its add-on app.
		case currentGOOS == "linux" && os.Getenv("TERMUX_VERSION") == "" &&
			(os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""):
			if localErr = writeLocalClipboard(text); localErr == nil {
				return false, nil
			}
		}
	}

	clipboardMu.Lock()
	defer clipboardMu.Unlock()
	if clipboardWriter == nil {
		err = errors.New("no terminal output")
	} else {
		// shortcut: some terminals drop OSC 52 texts over about 75 KB, and tmux needs "set-clipboard on".
		_, err = fmt.Fprintf(clipboardWriter, "\x1b]52;c;%s\x07", base64.StdEncoding.EncodeToString([]byte(text)))
	}
	if err != nil {
		return true, fmt.Errorf("copy to clipboard failed: %w", errors.Join(localErr, err))
	}
	return true, nil
}

// SetClipboardWriterForTest allows unit tests to stub clipboardWriter.
func SetClipboardWriterForTest(w io.Writer) func() {
	clipboardMu.Lock()
	orig := clipboardWriter
	clipboardWriter = w
	clipboardMu.Unlock()
	return func() {
		clipboardMu.Lock()
		clipboardWriter = orig
		clipboardMu.Unlock()
	}
}

// SetExecCommandForTest allows unit tests to stub execCommand.
func SetExecCommandForTest(fn func(name string, arg ...string) *exec.Cmd) func() {
	orig := execCommand
	execCommand = fn
	return func() { execCommand = orig }
}

// ClipboardResultMsg delivers the outcome of an asynchronous clipboard copy command.
type ClipboardResultMsg struct {
	Err         error
	Lines       int
	IsSelection bool
	ViaTerminal bool
}

// CopyTextCmd returns a tea.Cmd that copies text asynchronously using the given Clipboard.
func CopyTextCmd(c Clipboard, text string, lines int, isSelection bool) tea.Cmd {
	return func() tea.Msg {
		if c == nil {
			c = DefaultClipboard
		}
		msg := ClipboardResultMsg{Lines: lines, IsSelection: isSelection}
		if _, isSys := c.(SystemClipboard); isSys {
			msg.ViaTerminal, msg.Err = copyText(text)
		} else {
			msg.Err = c.Copy(text)
		}
		return msg
	}
}
