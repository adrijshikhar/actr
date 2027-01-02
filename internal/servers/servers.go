// Package servers keeps the list of other actr servers in servers.yaml.
// The file holds their access keys, so no error repeats its content.
package servers

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"gopkg.in/yaml.v3"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/filelock"
)

const (
	fileName = "servers.yaml"
	lockName = "servers.lock"
	// hostName means the server the page was loaded from.
	hostName = "host"
)

var (
	ErrNameTaken    = errors.New("a server with this name already exists")
	ErrNoSuchServer = errors.New("no such server")
)

// Server is one saved actr server.
type Server struct {
	Name    string `yaml:"name"`
	Address string `yaml:"address"`
	Key     string `yaml:"key"`
}

type file struct {
	Servers []Server `yaml:"servers"`
}

// Store reads and changes the saved servers of one config folder.
type Store struct{ dir string }

// Open returns the store of configDir. It does not touch the disk.
func Open(configDir string) *Store { return &Store{dir: configDir} }

// List returns the saved servers sorted by name.
func (s *Store) List() ([]Server, error) {
	path := filepath.Join(s.dir, fileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read saved servers: %w", err)
	}
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(data))
	// A misspelled field must not read as an empty list that the next change writes back.
	dec.KnownFields(true)
	err = dec.Decode(&f)
	if err == nil {
		// A second document would be dropped by the next change.
		err = dec.Decode(new(any))
	}
	if !errors.Is(err, io.EOF) {
		// The yaml error can quote a key, so it is left out.
		return nil, fmt.Errorf("%s is damaged: repair or remove it", path)
	}
	slices.SortFunc(f.Servers, func(a, b Server) int { return cmp.Compare(a.Name, b.Name) })
	return f.Servers, nil
}

// Get returns the saved server with this name.
func (s *Store) Get(name string) (Server, error) {
	list, err := s.List()
	if err != nil {
		return Server{}, err
	}
	i := indexOf(list, name)
	if i < 0 {
		return Server{}, ErrNoSuchServer
	}
	return list[i], nil
}

// Add saves a new server.
func (s *Store) Add(v Server) error {
	if err := checkName(v.Name); err != nil {
		return err
	}
	return s.change(func(list []Server) ([]Server, error) {
		if indexOf(list, v.Name) >= 0 {
			return nil, ErrNameTaken
		}
		return append(list, v), nil
	})
}

// Update replaces the server called name with what change makes of it; the name may change.
// change gets the entry as saved now, so that it keeps what others wrote meanwhile.
func (s *Store) Update(name string, change func(Server) Server) error {
	return s.change(func(list []Server) ([]Server, error) {
		i := indexOf(list, name)
		if i < 0 {
			return nil, ErrNoSuchServer
		}
		next := change(list[i])
		if err := checkName(next.Name); err != nil {
			return nil, err
		}
		if next.Name != name && indexOf(list, next.Name) >= 0 {
			return nil, ErrNameTaken
		}
		list[i] = next
		return list, nil
	})
}

// Remove forgets the server called name.
func (s *Store) Remove(name string) error {
	return s.change(func(list []Server) ([]Server, error) {
		i := indexOf(list, name)
		if i < 0 {
			return nil, ErrNoSuchServer
		}
		return slices.Delete(list, i, i+1), nil
	})
}

// change reads, edits and writes the list while no other process can.
func (s *Store) change(edit func([]Server) ([]Server, error)) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return fmt.Errorf("create config folder: %w", err)
	}
	lock, err := os.OpenFile(filepath.Join(s.dir, lockName), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("open lock of saved servers: %w", err)
	}
	defer func() { _ = lock.Close() }()
	if err := filelock.Lock(lock); err != nil {
		return fmt.Errorf("lock saved servers: %w", err)
	}
	defer func() { _ = filelock.Unlock(lock) }()

	list, err := s.List()
	if err != nil {
		return err
	}
	if list, err = edit(list); err != nil {
		return err
	}
	data, err := yaml.Marshal(file{Servers: list})
	if err != nil {
		return errors.New("encode saved servers")
	}
	if err := config.WriteFileAtomic(filepath.Join(s.dir, fileName), data, 0o600); err != nil {
		return fmt.Errorf("write saved servers: %w", err)
	}
	return nil
}

func checkName(name string) error {
	if name == hostName {
		return ErrNameTaken
	}
	return config.ValidateName(name)
}

func indexOf(list []Server, name string) int {
	return slices.IndexFunc(list, func(v Server) bool { return v.Name == name })
}
