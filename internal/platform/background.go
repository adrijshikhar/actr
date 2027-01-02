package platform

import (
	"context"
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

// BackgroundOutputWait is how long a command's output may stay open after the command exited.
var BackgroundOutputWait = 5 * time.Second

const backgroundNotice = "A background program is still running. Its output is no longer logged.\n"

type backgroundKey struct{}

// Background holds what a job's steps left running.
type Background struct {
	mu      sync.Mutex
	outputs []*Output
	atClose []func()
}

// WithBackground returns a context that collects the background programs of the commands started with it.
func WithBackground(ctx context.Context) (context.Context, *Background) {
	b := &Background{}
	return context.WithValue(ctx, backgroundKey{}, b), b
}

// Close stops the programs that still hold their output open, then runs the deferred clean-ups.
func (b *Background) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, o := range b.outputs {
		select {
		case <-o.done:
		default:
			killLeftoverGroup(o.cmd.Process.Pid)
			for _, r := range o.readers {
				_ = r.Close()
			}
		}
	}
	for _, f := range b.atClose {
		f()
	}
	b.outputs, b.atClose = nil, nil
}

// Output copies a command's output itself: os/exec would close the pipe on a program the command left running.
type Output struct {
	cmd        *exec.Cmd
	background *Background
	gates      []*gate
	stdout     *gate
	readers    []*os.File
	done       chan struct{} // closed when every reader reached the end
	open       bool
}

// gate passes writes on until it is shut, then discards them, so the program never blocks.
type gate struct {
	mu sync.Mutex
	w  io.Writer
}

func (g *gate) Write(p []byte) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.w != nil {
		if _, err := g.w.Write(p); err != nil {
			g.w = nil // an error here would stop the reader, and the program would get SIGPIPE
		}
	}
	return len(p), nil
}

func (g *gate) shut(last string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.w != nil && last != "" {
		_, _ = io.WriteString(g.w, last)
	}
	g.w = nil
}

// StartCommand starts cmd with its own pipes in front of cmd.Stdout and cmd.Stderr.
func StartCommand(ctx context.Context, cmd *exec.Cmd) (*Output, error) {
	o := &Output{cmd: cmd, done: make(chan struct{})}
	o.background, _ = ctx.Value(backgroundKey{}).(*Background)

	var writeEnds []*os.File
	defer func() {
		for _, w := range writeEnds {
			_ = w.Close()
		}
	}()
	closeReaders := func() {
		for _, r := range o.readers {
			_ = r.Close()
		}
	}
	pipe := func(w io.Writer) (io.Writer, *gate, error) {
		if _, isFile := w.(*os.File); isFile || w == nil {
			return w, nil, nil
		}
		r, pw, err := os.Pipe()
		if err != nil {
			return nil, nil, err
		}
		writeEnds = append(writeEnds, pw)
		o.readers = append(o.readers, r)
		g := &gate{w: w}
		o.gates = append(o.gates, g)
		return pw, g, nil
	}

	shared := sameWriter(cmd.Stdout, cmd.Stderr)
	var err error
	if cmd.Stdout, o.stdout, err = pipe(cmd.Stdout); err != nil {
		return nil, err
	}
	if shared {
		cmd.Stderr = cmd.Stdout
	} else if cmd.Stderr, _, err = pipe(cmd.Stderr); err != nil {
		closeReaders()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		closeReaders()
		return nil, err
	}

	var copying sync.WaitGroup
	for i, r := range o.readers {
		copying.Add(1)
		go func(g *gate, r *os.File) {
			defer copying.Done()
			_, _ = io.Copy(g, r)
			_ = r.Close()
		}(o.gates[i], r)
	}
	go func() {
		copying.Wait()
		close(o.done)
	}()
	return o, nil
}

// sameWriter is a == b, false for writers that cannot be compared, as in os/exec.
func sameWriter(a, b io.Writer) (same bool) {
	defer func() { _ = recover() }()
	return a == b
}

// Wait returns what cmd.Wait returns. Nothing is written to the command's writers after it returned.
func (o *Output) Wait() error {
	err := o.cmd.Wait()
	select {
	case <-o.done:
		return err
	case <-time.After(BackgroundOutputWait):
	}
	if o.stdout != nil {
		o.stdout.shut(backgroundNotice)
	}
	for _, g := range o.gates {
		g.shut("")
	}
	o.open = true
	if b := o.background; b != nil {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.outputs = append(b.outputs, o)
	}
	return err
}

// AtJobEnd defers f to Background.Close if Wait left a program running, and reports whether it did.
func (o *Output) AtJobEnd(f func()) bool {
	b := o.background
	if !o.open || b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.atClose = append(b.atClose, f)
	return true
}
