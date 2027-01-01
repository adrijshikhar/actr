package tui

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	tea "github.com/charmbracelet/bubbletea"
)

// Clipboard defines the capability to copy text to the system clipboard.
type Clipboard interface {
	Copy(text string) error
}

// SystemClipboard implements Clipboard using OSC 52 with fallback to pbcopy.
type SystemClipboard struct{}

// Copy sends text to the system clipboard.
func (s SystemClipboard) Copy(text string) error {
	return CopyText(text)
}

// DefaultClipboard is the default Clipboard implementation.
var DefaultClipboard Clipboard = SystemClipboard{}

var (
	clipboardMu     sync.Mutex
	clipboardWriter io.Writer = os.Stdout
	execCommand               = exec.Command
	currentGOOS               = runtime.GOOS
)

// CopyText copies text to the system clipboard using OSC 52 escape sequences
// with a fallback to macOS pbcopy when running on darwin.
func CopyText(text string) error {
	return copyTextInternal(text, true)
}

func copyTextInternal(text string, allowStdoutOSC52 bool) error {
	var oscErr error
	clipboardMu.Lock()
	w := clipboardWriter
	if w != nil && (allowStdoutOSC52 || w != os.Stdout) {
		b64 := base64.StdEncoding.EncodeToString([]byte(text))
		osc52 := fmt.Sprintf("\x1b]52;c;%s\x07", b64)
		_, oscErr = fmt.Fprint(w, osc52)
	}
	clipboardMu.Unlock()

	if currentGOOS == "darwin" {
		cmd := execCommand("pbcopy")
		cmd.Stdin = strings.NewReader(text)
		if pbErr := cmd.Run(); pbErr != nil {
			if oscErr != nil {
				return fmt.Errorf("copy to clipboard failed: pbcopy: %w; osc52: %w", pbErr, oscErr)
			}
			return pbErr
		}
		return nil
	}

	return oscErr
}

// ClipboardCopy is an alias for CopyText.
func ClipboardCopy(text string) error {
	return CopyText(text)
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
}

// CopyTextCmd returns a tea.Cmd that copies text asynchronously using the given Clipboard.
// When using the default SystemClipboard inside Bubbletea, it avoids writing raw OSC 52 bytes
// directly to os.Stdout from a background goroutine to prevent racing the terminal renderer.
func CopyTextCmd(c Clipboard, text string, lines int, isSelection bool) tea.Cmd {
	return func() tea.Msg {
		var err error
		if c != nil {
			if _, isSys := c.(SystemClipboard); isSys {
				err = copyTextInternal(text, false)
			} else {
				err = c.Copy(text)
			}
		} else {
			if _, isSys := DefaultClipboard.(SystemClipboard); isSys {
				err = copyTextInternal(text, false)
			} else {
				err = DefaultClipboard.Copy(text)
			}
		}
		return ClipboardResultMsg{Err: err, Lines: lines, IsSelection: isSelection}
	}
}
