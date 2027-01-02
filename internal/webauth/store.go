// Package webauth keeps the access keys and login sessions of the web server.
package webauth

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/adrijshikhar/actr/internal/config"
	"github.com/adrijshikhar/actr/internal/filelock"
	"github.com/adrijshikhar/actr/internal/logger"
)

const (
	// KeyPrefix starts every access key.
	KeyPrefix = "actr_key_"
	// SettingName is the name under which the key from the settings is listed.
	SettingName = "(setting)"

	authFile          = "auth.json"
	lockFile          = "auth.lock"
	lastUsedWriteStep = 5 * time.Minute
)

var (
	ErrNameTaken  = errors.New("a key with this name exists already")
	ErrNoSuchKey  = errors.New("no key with this name")
	ErrSettingKey = errors.New(`"(setting)" is auth_token in web.yaml or config.yaml, or ACTR_WEB_TOKEN: change it there`)

	errUnchanged = errors.New("nothing to change")
)

// Key describes one access key. The key itself is never kept.
type Key struct {
	Name     string    `json:"name"`
	Role     Role      `json:"role"`
	Created  time.Time `json:"created,omitzero"`
	Expires  time.Time `json:"expires,omitzero"`   // zero = never
	LastUsed time.Time `json:"last_used,omitzero"` // zero = never
	Setting  bool      `json:"setting,omitempty"`
}

// Access is what a valid key or session gives.
type Access struct {
	KeyName string
	Role    Role
	Local   bool // from a local code, bound to no key
}

type storedKey struct {
	Key
	Hash []byte `json:"hash"`
}

type state struct {
	Keys     []storedKey `json:"keys,omitempty"`
	Sessions []session   `json:"sessions,omitempty"`
	Codes    []loginCode `json:"codes,omitempty"`
}

// damagedError means auth.json cannot be read or parsed.
type damagedError struct{ err error }

func (e *damagedError) Error() string { return e.err.Error() }
func (e *damagedError) Unwrap() error { return e.err }

// Store holds the keys and sessions of one config folder. It is safe for
// concurrent use, also by several processes.
type Store struct {
	// NoLocal refuses local codes and sessions; set it before use when others can reach the server.
	NoLocal bool

	mu      sync.Mutex
	dir     string
	setting []byte // hash of the setting key, nil without one
	now     func() time.Time

	data   state       // last read of auth.json; all there is without a folder
	info   os.FileInfo // of the file behind data, nil = read again
	broken error       // set while the file is damaged
	mem    state       // sessions and codes of the setting while the file is damaged
}

// Open returns the store of configDir; "" keeps everything in memory.
// settingKey is the key from the settings, "" for none.
func Open(configDir, settingKey string) *Store {
	s := &Store{dir: configDir, now: time.Now}
	if settingKey != "" {
		s.setting = hash(settingKey)
	}
	return s
}

// Keys lists the setting key first, then the others by name.
func (s *Store) Keys() ([]Key, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(); err != nil {
		return nil, err
	}
	var keys []Key
	for _, k := range s.data.Keys {
		keys = append(keys, k.Key)
	}
	slices.SortFunc(keys, func(a, b Key) int { return cmp.Compare(a.Name, b.Name) })
	if s.setting != nil {
		keys = append([]Key{{Name: SettingName, Role: Admin, Setting: true}}, keys...)
	}
	return keys, nil
}

// CreateKey makes a key and returns it; lifetime 0 never expires.
func (s *Store) CreateKey(name string, role Role, lifetime time.Duration) (string, error) {
	if config.ValidateName(name) != nil {
		// The name is not repeated: someone may have pasted a key here.
		return "", errors.New("a key name is 1 to 40 of a-z, 0-9 and '-', with no '-' at either end")
	}
	if _, err := ParseRole(string(role)); err != nil {
		return "", err
	}
	if lifetime < 0 {
		return "", errors.New("the lifetime of a key cannot be negative")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var key string
	err := s.modify(func(st *state) error {
		if indexOf(st.Keys, name) >= 0 {
			return ErrNameTaken
		}
		key = s.addKey(st, name, role, lifetime)
		return nil
	})
	if err != nil {
		return "", err
	}
	return key, nil
}

// CreateFirstKey makes the admin key "main" when nothing can log in yet.
// Otherwise it returns "" and no error.
func (s *Store) CreateFirstKey() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.load(); err != nil {
		return "", err
	}
	if s.setting != nil || len(s.data.Keys) > 0 {
		return "", nil
	}
	var key string
	err := s.modify(func(st *state) error {
		if len(st.Keys) > 0 {
			return errUnchanged
		}
		key = s.addKey(st, "main", Admin, 0)
		return nil
	})
	if err != nil {
		return "", err
	}
	return key, nil
}

// RotateKey replaces a key, keeping its name, role and lifetime.
func (s *Store) RotateKey(name string) (string, error) {
	if name == SettingName {
		return "", ErrSettingKey
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var key string
	err := s.modify(func(st *state) error {
		i := indexOf(st.Keys, name)
		if i < 0 {
			return ErrNoSuchKey
		}
		old := st.Keys[i]
		var lifetime time.Duration
		if !old.Expires.IsZero() {
			lifetime = old.Expires.Sub(old.Created)
		}
		st.Keys = slices.Delete(st.Keys, i, i+1)
		dropGrants(st, old.Hash)
		key = s.addKey(st, name, old.Role, lifetime)
		return nil
	})
	if err != nil {
		return "", err
	}
	return key, nil
}

// RevokeKey removes a key with its sessions and codes.
func (s *Store) RevokeKey(name string) error {
	if name == SettingName {
		return ErrSettingKey
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.modify(func(st *state) error {
		i := indexOf(st.Keys, name)
		if i < 0 {
			return ErrNoSuchKey
		}
		dropGrants(st, st.Keys[i].Hash)
		st.Keys = slices.Delete(st.Keys, i, i+1)
		return nil
	})
}

// CheckKey reports what a key may do.
func (s *Store) CheckKey(candidate string) (Access, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.load() // logged there; a damaged file leaves only the setting
	access, i, ok := s.resolve(s.data.Keys, hash(candidate))
	if ok {
		s.touch(i)
	}
	return access, ok
}

// addKey appends a new key to st and returns the key itself.
func (s *Store) addKey(st *state, name string, role Role, lifetime time.Duration) string {
	raw := random()
	key := KeyPrefix + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw))
	stored := storedKey{Key: Key{Name: name, Role: role, Created: s.now()}, Hash: hash(key)}
	if lifetime > 0 {
		stored.Expires = stored.Created.Add(lifetime)
	}
	st.Keys = append(st.Keys, stored)
	return key
}

// resolve finds the key with this hash that is valid now; the index is -1 for the setting.
func (s *Store) resolve(keys []storedKey, h []byte) (Access, int, bool) {
	if s.setting != nil && same(s.setting, h) {
		return Access{KeyName: SettingName, Role: Admin}, -1, true
	}
	for i, k := range keys {
		if same(k.Hash, h) && (k.Expires.IsZero() || s.now().Before(k.Expires)) {
			return Access{KeyName: k.Name, Role: k.Role}, i, true
		}
	}
	return Access{}, -1, false
}

func (s *Store) stale(k Key) bool { return s.now().Sub(k.LastUsed) >= lastUsedWriteStep }

// touch writes the last use of the key at i of s.data, at most every 5 minutes.
func (s *Store) touch(i int) {
	if i < 0 || !s.stale(s.data.Keys[i].Key) {
		return
	}
	h := s.data.Keys[i].Hash
	err := s.modify(func(st *state) error {
		_, j, ok := s.resolve(st.Keys, h)
		if !ok || j < 0 || !s.stale(st.Keys[j].Key) {
			return errUnchanged
		}
		st.Keys[j].LastUsed = s.now()
		return nil
	})
	if err != nil {
		logger.Debug("could not record the last use of an access key", "error", err)
	}
}

// load brings s.data up to date with auth.json. s.mu must be held.
func (s *Store) load() error {
	if s.dir == "" {
		return nil
	}
	path := filepath.Join(s.dir, authFile)
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		s.data, s.info, s.broken = state{}, nil, nil
		return nil
	}
	if err == nil && s.info != nil && info.Size() == s.info.Size() &&
		info.ModTime().Equal(s.info.ModTime()) && os.SameFile(info, s.info) {
		return s.broken
	}
	var data state
	var read os.FileInfo
	if err == nil {
		read, err = readState(path, &data)
	}
	if err != nil {
		err = &damagedError{fmt.Errorf("%s: %w", path, err)}
		if s.broken == nil {
			logger.Error("access keys cannot be read; no key from this file works", "error", err)
		}
		data = state{}
	}
	// read is nil when the file could not be opened, so that is tried again.
	s.data, s.info, s.broken = data, read, err
	return err
}

// readState parses the file; the FileInfo is of the very file that was read.
func readState(path string, data *state) (os.FileInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	return info, json.Unmarshal(raw, data)
}

// modify changes auth.json under the file lock: read again, run fn, write.
// fn returns errUnchanged to leave the file alone. s.mu must be held.
func (s *Store) modify(fn func(*state) error) error {
	if s.dir != "" {
		if err := os.MkdirAll(s.dir, 0o700); err != nil {
			return fmt.Errorf("create config dir %s: %w", s.dir, err)
		}
		lock, err := os.OpenFile(filepath.Join(s.dir, lockFile), os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			return fmt.Errorf("open %s: %w", lockFile, err)
		}
		defer func() { _ = lock.Close() }()
		if err := filelock.Lock(lock); err != nil {
			return fmt.Errorf("lock %s: %w", lock.Name(), err)
		}
		defer func() { _ = filelock.Unlock(lock) }()
		s.info = nil
		if err := s.load(); err != nil {
			return err
		}
		// fn changes s.data in place, so the next use reads the file again.
		defer func() { s.info = nil }()
	}
	s.prune(&s.data)
	if err := fn(&s.data); err != nil {
		if errors.Is(err, errUnchanged) {
			return nil
		}
		return err
	}
	if s.dir == "" {
		return nil
	}
	raw, err := json.Marshal(s.data)
	if err != nil {
		return fmt.Errorf("encode %s: %w", authFile, err)
	}
	path := filepath.Join(s.dir, authFile)
	if err := config.WriteFileAtomic(path, raw, 0o600); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func indexOf(keys []storedKey, name string) int {
	return slices.IndexFunc(keys, func(k storedKey) bool { return k.Name == name })
}

func random() []byte {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails since Go 1.24
	return b
}

func hash(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

func same(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }
