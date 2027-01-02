package webauth

import (
	"encoding/base64"
	"slices"
	"time"
)

const (
	sessionLifetime = 30 * 24 * time.Hour
	codeLifetime    = 60 * time.Second
)

type session struct {
	ID      []byte    `json:"id"`
	Proof   []byte    `json:"proof"`
	Key     []byte    `json:"key"` // hash of the key it was made with
	Expires time.Time `json:"expires"`
	Local   bool      `json:"local,omitempty"` // no key
}

type loginCode struct {
	Code    []byte    `json:"code"`
	Key     []byte    `json:"key"`
	Expires time.Time `json:"expires"`
	Local   bool      `json:"local,omitempty"` // no key
}

// Login is a new session. SessionID and Proof are given out once.
type Login struct {
	SessionID, Proof string
	Role             Role
	Expires          time.Time
}

// LogIn starts a session for a key; false means the key does not work.
func (s *Store) LogIn(candidate string) (Login, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.load()
	key := hash(candidate)
	access, _, ok := s.resolve(s.data.Keys, key)
	if !ok {
		return Login{}, false, nil
	}
	var login Login
	found := false
	err := s.grant(access, func(st *state) error {
		now, i, ok := s.resolve(st.Keys, key)
		if !ok {
			return errUnchanged
		}
		if i >= 0 && s.stale(st.Keys[i].Key) {
			st.Keys[i].LastUsed = s.now()
		}
		login, found = s.addSession(st, key, now.Role), true
		return nil
	})
	if err != nil {
		return Login{}, false, err
	}
	return login, found, nil
}

// NewCode makes a one-time login code for a key, valid for 60 seconds.
func (s *Store) NewCode(candidate string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.load()
	key := hash(candidate)
	access, _, ok := s.resolve(s.data.Keys, key)
	if !ok {
		return "", ErrNoSuchKey
	}
	code := token()
	err := s.grant(access, func(st *state) error {
		if _, _, ok := s.resolve(st.Keys, key); !ok {
			return ErrNoSuchKey
		}
		st.Codes = append(st.Codes, loginCode{Code: hash(code), Key: key, Expires: s.now().Add(codeLifetime)})
		return nil
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

// UseCode turns a code into a session, once.
func (s *Store) UseCode(code string) (Login, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := hash(code)
	var login Login
	found := false
	use := func(st *state) error {
		i := slices.IndexFunc(st.Codes, func(c loginCode) bool { return same(c.Code, h) })
		if i < 0 {
			return errUnchanged
		}
		c := st.Codes[i]
		access, ok := Access{Role: Admin}, !s.NoLocal
		if !c.Local {
			access, _, ok = s.resolve(st.Keys, c.Key)
		}
		if !ok || !s.now().Before(c.Expires) {
			return errUnchanged
		}
		st.Codes = slices.Delete(st.Codes, i, i+1)
		login, found = s.addSession(st, c.Key, access.Role), true
		st.Sessions[len(st.Sessions)-1].Local = c.Local
		return nil
	}
	// Codes in memory first: they were made while the file was damaged.
	_ = use(&s.mem)
	if found {
		return login, true, nil
	}
	_ = s.load()
	if !slices.ContainsFunc(s.data.Codes, func(c loginCode) bool { return same(c.Code, h) }) {
		return Login{}, false, nil
	}
	if err := s.modify(use); err != nil {
		return Login{}, false, err
	}
	return login, found, nil
}

// CheckSession reports what a session may do. Both parts must match.
func (s *Store) CheckSession(id, proof string) (Access, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.load()
	idHash, proofHash := hash(id), hash(proof)
	for _, sessions := range [][]session{s.data.Sessions, s.mem.Sessions} {
		for _, se := range sessions {
			if !same(se.ID, idHash) || !same(se.Proof, proofHash) || !s.now().Before(se.Expires) {
				continue
			}
			if se.Local {
				if s.NoLocal {
					return Access{}, false
				}
				return Access{Role: Admin, Local: true}, true
			}
			access, i, ok := s.resolve(s.data.Keys, se.Key)
			if ok {
				s.touch(i)
			}
			return access, ok
		}
	}
	return Access{}, false
}

// LogOut ends a session.
func (s *Store) LogOut(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := hash(id)
	match := func(se session) bool { return same(se.ID, h) }
	if slices.ContainsFunc(s.mem.Sessions, match) {
		s.mem.Sessions = slices.DeleteFunc(s.mem.Sessions, match)
		return nil
	}
	if err := s.load(); err != nil {
		return err
	}
	if !slices.ContainsFunc(s.data.Sessions, match) {
		return nil
	}
	return s.modify(func(st *state) error {
		st.Sessions = slices.DeleteFunc(st.Sessions, match)
		return nil
	})
}

// grant adds a session or code to the file; for the setting, which has to keep
// working, it goes to memory when the file is damaged.
func (s *Store) grant(access Access, add func(*state) error) error {
	err := s.modify(add)
	if err != nil && s.broken != nil && access.KeyName == SettingName {
		s.prune(&s.mem)
		err = add(&s.mem)
	}
	return err
}

func (s *Store) addSession(st *state, key []byte, role Role) Login {
	login := Login{SessionID: token(), Proof: token(), Role: role, Expires: s.now().Add(sessionLifetime)}
	st.Sessions = append(st.Sessions, session{
		ID: hash(login.SessionID), Proof: hash(login.Proof), Key: key, Expires: login.Expires,
	})
	return login
}

// prune drops what is over. A grant with an unknown key stays: another process
// may know a setting that this one does not.
func (s *Store) prune(st *state) {
	now := s.now()
	st.Sessions = slices.DeleteFunc(st.Sessions, func(se session) bool { return !now.Before(se.Expires) })
	st.Codes = slices.DeleteFunc(st.Codes, func(c loginCode) bool { return !now.Before(c.Expires) })
}

// dropGrants removes the sessions and codes of one key.
func dropGrants(st *state, key []byte) {
	st.Sessions = slices.DeleteFunc(st.Sessions, func(se session) bool { return same(se.Key, key) })
	st.Codes = slices.DeleteFunc(st.Codes, func(c loginCode) bool { return same(c.Key, key) })
}

func token() string { return base64.RawURLEncoding.EncodeToString(random()) }
