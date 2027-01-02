package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/adrijshikhar/actr/internal/monitor"
	"github.com/adrijshikhar/actr/internal/web"
	"github.com/stretchr/testify/require"
)

// world is every outside thing the manager can reach: no test runs a program, a service or the network.
type world struct {
	t   *testing.T
	mu  sync.Mutex
	log []string

	tag       string
	archive   []byte
	sums      string // overrides the checksum file
	downloads int

	running    bool // the service
	socket     bool // the daemon answers
	startWorks func(program string) bool
	holdErr    error
	active     []int // answers of Hold, the last one repeats
	jobs       int
	brewGives  string
	noUptime   bool   // an old daemon
	version    string // what the daemon reports
	stopErr    error  // the daemon stays as it is

	exe string
}

func newWorld(t *testing.T) *world {
	dir := t.TempDir()
	w := &world{t: t, tag: "v0.6.0", running: true, socket: true, active: []int{0}, brewGives: "0.6.0",
		exe: filepath.Join(dir, "actr"), startWorks: func(string) bool { return true }}
	require.NoError(t, os.WriteFile(w.exe, []byte("0.5.0"), 0o755))
	w.archive = tarGz(t, map[string]string{"README.md": "x", "actr": "0.6.0"})
	return w
}

func tarGz(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range files {
		require.NoError(t, tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}))
		_, err := tw.Write([]byte(body))
		require.NoError(t, err)
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	return buf.Bytes()
}

func (w *world) note(s string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.log = append(w.log, s)
}

func (w *world) events() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Join(w.log, " ")
}

func (w *world) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	w.mu.Lock()
	defer w.mu.Unlock()
	const name = "actr_0.6.0_linux_amd64.tar.gz"
	switch {
	case strings.HasSuffix(r.URL.Path, "/latest"):
		_, _ = fmt.Fprintf(rw, `{"tag_name":%q}`, w.tag)
	case strings.HasSuffix(r.URL.Path, "/v0.6.0/checksums.txt"):
		if w.sums != "" {
			_, _ = rw.Write([]byte(w.sums))
			return
		}
		sum := sha256.Sum256(w.archive)
		_, _ = fmt.Fprintf(rw, "%s  %s\n", hex.EncodeToString(sum[:]), name)
	case strings.HasSuffix(r.URL.Path, "/v0.6.0/"+name):
		w.downloads++
		_, _ = rw.Write(w.archive)
	default:
		http.NotFound(rw, r)
	}
}

// run plays a program: "--version" prints the file's content, brew "upgrade" rewrites the linked program.
func (w *world) run(_ context.Context, name string, args ...string) ([]byte, error) {
	if args[0] == "--version" {
		data, err := os.ReadFile(name)
		return []byte("actr version " + string(data) + "\n"), err
	}
	w.note("brew:" + strings.Join(args, ","))
	if args[0] == "upgrade" {
		link := filepath.Join(filepath.Dir(name), "actr")
		return nil, os.WriteFile(link, []byte(w.brewGives), 0o755)
	}
	return nil, nil
}

func (w *world) GetSnapshot(context.Context) (*monitor.Snapshot, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.socket {
		return nil, fs.ErrNotExist
	}
	snap := &monitor.Snapshot{ActiveJobs: make([]*monitor.JobInfo, w.jobs), UptimeSeconds: 3600, Version: w.version}
	if w.noUptime {
		snap.UptimeSeconds = 0
	}
	return snap, nil
}

func (w *world) SetHold(context.Context, time.Duration) (int, int, error) {
	w.note("hold")
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.socket {
		return 0, 0, fs.ErrNotExist
	}
	if w.holdErr != nil {
		return 0, 0, w.holdErr
	}
	active := w.active[0]
	if len(w.active) > 1 {
		w.active = w.active[1:]
	}
	return active, 0, nil
}

func (w *world) ReleaseHold(context.Context) error { w.note("release"); return nil }

func (w *world) service() Service {
	return Service{
		Status: func() (string, error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			if w.running {
				return "running", nil
			}
			return "installed/stopped", nil
		},
		Stop: func() error {
			w.note("stop")
			w.mu.Lock()
			defer w.mu.Unlock()
			if w.stopErr != nil {
				return w.stopErr
			}
			w.running, w.socket = false, false
			return nil
		},
		Start: func() error {
			data, err := os.ReadFile(w.exe)
			w.note("start:" + string(data))
			w.mu.Lock()
			defer w.mu.Unlock()
			if w.startWorks(string(data)) {
				w.running, w.socket = true, true
			}
			return err
		},
	}
}

func (w *world) manager(mutate ...func(*Config)) *Manager {
	srv := httptest.NewServer(w)
	w.t.Cleanup(srv.Close)
	cfg := Config{
		Version: "0.5.0", ConfigDir: w.t.TempDir(), Executable: w.exe, GOOS: "linux", GOARCH: "amd64",
		Daemon: w, Service: w.service(), Run: w.run,
		Lock:    func() func() { w.note("lock"); return func() { w.note("unlock") } },
		StopWeb: func() { w.note("stopweb") },
	}
	for _, f := range mutate {
		f(&cfg)
	}
	ctx, cancel := context.WithCancel(context.Background())
	m := New(ctx, cfg)
	w.t.Cleanup(func() { cancel(); m.wait() })
	m.latestURL, m.downloadBase = srv.URL+"/latest", srv.URL
	m.poll, m.renew = time.Millisecond, time.Millisecond
	m.startTimeout, m.stopTimeout = 100*time.Millisecond, 100*time.Millisecond
	return m
}

func status(t *testing.T, m *Manager) web.UpdateStatus {
	st, err := m.Status(context.Background())
	require.NoError(t, err)
	return st
}

// install checks, installs and waits for the background work to end.
func install(t *testing.T, m *Manager, whenIdle bool) web.UpdateStatus {
	_, err := m.Check(context.Background())
	require.NoError(t, err)
	require.NoError(t, m.Install(context.Background(), whenIdle))
	m.wait()
	return status(t, m)
}

func content(t *testing.T, path string) string {
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(data)
}

func sumLine(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]) + "  actr_0.6.0_linux_amd64.tar.gz\n"
}

func strings64(s string) string { return strings.Repeat(s, 64) }

func twice(s string) string { return s + s }
