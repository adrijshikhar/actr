package tui

import (
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// No test in this package may reach the real clipboard or the real terminal.
func TestMain(m *testing.M) {
	clipboardWriter = io.Discard
	execCommand = func(string, ...string) *exec.Cmd { return exec.Command("/nonexistent/clipboard-tool") }
	writeLocalClipboard = func(string) error { return errors.New("stubbed in tests") }
	os.Exit(m.Run())
}

type clipboardCalls struct {
	pbcopy, local int
	terminal      bytes.Buffer
}

func stubClipboard(t *testing.T, goos string, env map[string]string, pbcopyFails, localFails bool) *clipboardCalls {
	t.Helper()
	for _, k := range []string{"SSH_CONNECTION", "SSH_TTY", "DISPLAY", "WAYLAND_DISPLAY", "TERMUX_VERSION"} {
		t.Setenv(k, env[k])
	}
	calls := &clipboardCalls{}
	oldGOOS, oldCmd, oldLocal := currentGOOS, execCommand, writeLocalClipboard
	restoreWriter := SetClipboardWriterForTest(&calls.terminal)
	t.Cleanup(func() {
		currentGOOS, execCommand, writeLocalClipboard = oldGOOS, oldCmd, oldLocal
		restoreWriter()
	})
	currentGOOS = goos
	execCommand = func(name string, _ ...string) *exec.Cmd {
		assert.Equal(t, "pbcopy", name)
		calls.pbcopy++
		if pbcopyFails {
			return exec.Command("/nonexistent/clipboard-tool")
		}
		// The test binary itself, running no test: exits 0 on every platform.
		return exec.Command(os.Args[0], "-test.run=^$")
	}
	writeLocalClipboard = func(string) error {
		calls.local++
		if localFails {
			return errors.New("no clipboard tool")
		}
		return nil
	}
	return calls
}

func TestCopyOrder(t *testing.T) {
	x11 := map[string]string{"DISPLAY": ":0"}
	tests := []struct {
		name                    string
		goos                    string
		env                     map[string]string
		pbcopyFails, localFails bool
		pbcopy, local           int
		viaTerminal             bool
	}{
		{name: "mac uses pbcopy only", goos: "darwin", pbcopy: 1},
		{name: "mac falls back to the terminal", goos: "darwin", pbcopyFails: true, pbcopy: 1, viaTerminal: true},
		{name: "mac over SSH_TTY", goos: "darwin", env: map[string]string{"SSH_TTY": "/dev/ttys1"}, viaTerminal: true},
		{name: "linux X11", goos: "linux", env: x11, local: 1},
		{name: "linux Wayland", goos: "linux", env: map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, local: 1},
		{name: "linux tool fails", goos: "linux", env: x11, localFails: true, local: 1, viaTerminal: true},
		{name: "linux without display", goos: "linux", viaTerminal: true},
		{name: "linux over SSH with display", goos: "linux", env: map[string]string{"DISPLAY": ":10", "SSH_CONNECTION": "a 1 b 22"}, viaTerminal: true},
		{name: "Termux with display", goos: "linux", env: map[string]string{"DISPLAY": ":0", "TERMUX_VERSION": "0.118"}, viaTerminal: true},
		{name: "android", goos: "android", env: x11, viaTerminal: true},
		{name: "windows", goos: "windows", viaTerminal: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := stubClipboard(t, tt.goos, tt.env, tt.pbcopyFails, tt.localFails)
			text := "line one\nline two ⚡"

			msg := CopyTextCmd(SystemClipboard{}, text, 2, false)().(ClipboardResultMsg)

			require.NoError(t, msg.Err)
			assert.Equal(t, tt.viaTerminal, msg.ViaTerminal)
			assert.Equal(t, tt.pbcopy, calls.pbcopy)
			assert.Equal(t, tt.local, calls.local)
			want := ""
			if tt.viaTerminal {
				want = "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\x07"
			}
			assert.Equal(t, want, calls.terminal.String())
		})
	}
}

func TestCopyText_ErrorOnlyWhenEveryWayFails(t *testing.T) {
	stubClipboard(t, "darwin", nil, true, true)
	defer SetClipboardWriterForTest(nil)()

	assert.Error(t, CopyText("x"))
}

func TestOutput_WritesWaitForTheLock(t *testing.T) {
	r, w, err := os.Pipe()
	require.NoError(t, err)
	defer func() { _ = r.Close(); _ = w.Close() }()
	out := &lockedFile{File: w}
	// Bubble Tea finds the terminal size only through its term.File interface.
	var _ interface {
		io.ReadWriteCloser
		Fd() uintptr
	} = out

	for name, write := range map[string]func(){
		"Write":       func() { _, _ = out.Write([]byte("a")) },
		"WriteString": func() { _, _ = io.WriteString(out, "b") },
	} {
		done := make(chan struct{})
		out.Lock()
		go func() { write(); close(done) }()
		select {
		case <-done:
			t.Errorf("%s did not wait for the lock", name)
		case <-time.After(50 * time.Millisecond):
		}
		out.Unlock()
		<-done
	}
}

func TestClipboardToast(t *testing.T) {
	tests := []struct {
		msg  ClipboardResultMsg
		want string
	}{
		{ClipboardResultMsg{Lines: 12}, "✓ Copied 12 lines to clipboard"},
		{ClipboardResultMsg{Lines: 1}, "✓ Copied 1 line to clipboard"},
		{ClipboardResultMsg{Lines: 3, IsSelection: true}, "✓ Copied selection to clipboard"},
		{ClipboardResultMsg{Lines: 12, ViaTerminal: true}, "Sent 12 lines to the clipboard of your terminal"},
		{ClipboardResultMsg{Lines: 1, ViaTerminal: true}, "Sent 1 line to the clipboard of your terminal"},
		{ClipboardResultMsg{IsSelection: true, ViaTerminal: true}, "Sent selection to the clipboard of your terminal"},
	}
	for _, tt := range tests {
		m := NewDashboardModel(testSocketPath(t))
		m.Update(tt.msg)
		assert.Equal(t, tt.want, m.ToastMsg())
	}
}

type mockClipboard struct {
	copied string
	err    error
}

func (m *mockClipboard) Copy(text string) error {
	m.copied = text
	return m.err
}

func TestClipboardInterface(t *testing.T) {
	mock := &mockClipboard{}
	var cb Clipboard = mock
	if err := cb.Copy("interface test"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if mock.copied != "interface test" {
		t.Fatalf("expected copied text 'interface test', got %q", mock.copied)
	}

	model := NewDashboardModel("/tmp/test.sock").WithClipboard(mock)
	if model.clipboard != mock {
		t.Fatalf("expected custom clipboard to be set")
	}

	model.SetClipboard(DefaultClipboard)
	if model.clipboard != DefaultClipboard {
		t.Fatalf("expected DefaultClipboard to be set")
	}
}
