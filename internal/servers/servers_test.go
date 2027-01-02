package servers

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

func names(t *testing.T, s *Store) []string {
	t.Helper()
	list, err := s.List()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, v := range list {
		out = append(out, v.Name)
	}
	return out
}

// to is a change that replaces the whole entry.
func to(v Server) func(Server) Server { return func(Server) Server { return v } }

func TestStore_AddUpdateRemove(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "not-yet-there")
	s := Open(dir)
	if got := names(t, s); len(got) != 0 {
		t.Fatalf("no file: got %v", got)
	}

	for _, n := range []string{"b", "a"} {
		if err := s.Add(Server{Name: n, Address: "http://x:1", Key: "k-" + n}); err != nil {
			t.Fatal(err)
		}
	}
	if got := names(t, s); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("got %v", got)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dir, "servers.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode %v", info.Mode().Perm())
		}
	}
	for _, n := range []string{"a", "host"} {
		if err := s.Add(Server{Name: n}); !errors.Is(err, ErrNameTaken) {
			t.Errorf("Add %q: %v", n, err)
		}
	}
	if err := s.Add(Server{Name: "Bad Name"}); err == nil {
		t.Error("Add accepted a bad name")
	}

	for name, want := range map[string]error{"b": ErrNameTaken, "host": ErrNameTaken} {
		if err := s.Update("a", to(Server{Name: name})); !errors.Is(err, want) {
			t.Errorf("rename to %q: %v", name, err)
		}
	}
	if err := s.Update("a", to(Server{Name: "Bad Name"})); err == nil {
		t.Error("Update accepted a bad name")
	}
	if err := s.Update("nope", to(Server{Name: "c"})); !errors.Is(err, ErrNoSuchServer) {
		t.Errorf("Update unknown: %v", err)
	}
	if err := s.Update("a", to(Server{Name: "a", Address: "http://y:2", Key: "k2"})); err != nil {
		t.Fatalf("same name: %v", err)
	}
	if err := s.Update("a", to(Server{Name: "c", Address: "http://y:2", Key: "k2"})); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if got, err := s.Get("c"); err != nil || got != (Server{Name: "c", Address: "http://y:2", Key: "k2"}) {
		t.Fatalf("Get: %+v, %v", got.Name, err)
	}
	if _, err := s.Get("a"); !errors.Is(err, ErrNoSuchServer) {
		t.Errorf("Get old name: %v", err)
	}

	if err := s.Remove("c"); err != nil {
		t.Fatal(err)
	}
	if err := s.Remove("c"); !errors.Is(err, ErrNoSuchServer) {
		t.Errorf("Remove twice: %v", err)
	}
	if got := names(t, s); !slices.Equal(got, []string{"b"}) {
		t.Fatalf("got %v", got)
	}
}

func TestStore_TwoStoresLoseNothing(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i, s := range []*Store{Open(dir), Open(dir)} {
		for j := range 20 {
			wg.Go(func() {
				if err := s.Add(Server{Name: fmt.Sprintf("s%d-%d", i, j)}); err != nil {
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()
	if got := names(t, Open(dir)); len(got) != 40 {
		t.Fatalf("got %d servers", len(got))
	}
}

func TestStore_DamagedFileIsKept(t *testing.T) {
	for _, content := range []string{
		"actr_key_secret",
		"servers: actr_key_secret",
		"server:\n  - name: a\n    key: actr_key_secret\n",
		"servers: [",
		"servers:\n  - name: a\n    key: actr_key_secret\n---\nservers:\n  - name: c\n",
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "servers.yaml")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		s := Open(dir)
		_, listErr := s.List()
		_, getErr := s.Get("a")
		for _, err := range []error{
			listErr, getErr,
			s.Add(Server{Name: "b"}),
			s.Update("a", to(Server{Name: "b"})),
			s.Remove("a"),
		} {
			if err == nil || !strings.Contains(err.Error(), path) {
				t.Errorf("%q: error must name the file, got %v", content, err)
			} else if strings.Contains(strings.Replace(err.Error(), path, "", 1), "actr_") {
				t.Errorf("error shows the key: %v", err)
			}
		}
		if got, _ := os.ReadFile(path); !bytes.Equal(got, []byte(content)) {
			t.Errorf("%q: file changed to %q", content, got)
		}
	}
}
