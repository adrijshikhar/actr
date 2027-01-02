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
	Expires time.Time `json:"expires"`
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
	if _, _, ok := s.resolve(s.data.Keys, key); !ok {
		return Login{}, false, nil
	}
	var login Login
	found := false
	err := s.modify(func(st *state) error {
		now, i, ok := s.resolve(st.Keys, key)
		if !ok {
			return errUnchanged
		}
		s.markUsed(st, i)
		login, found = s.addSession(st, key, now.Role), true
		return nil
	})
	if err != nil {
		return Login{}, false, err
	}
	return login, found, nil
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
		if s.NoLocal || !s.now().Before(c.Expires) {
			return errUnchanged
		}
		st.Codes = slices.Delete(st.Codes, i, i+1)
		login, found = s.addSession(st, nil, Admin), true
		st.Sessions[len(st.Sessions)-1].Local = true
		return nil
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
	for _, se := range s.data.Sessions {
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
	return Access{}, false
}

// LogOut ends a session.
func (s *Store) LogOut(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := hash(id)
	match := func(se session) bool { return same(se.ID, h) }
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

func (s *Store) addSession(st *state, key []byte, role Role) Login {
	login := Login{SessionID: token(), Proof: token(), Role: role, Expires: s.now().Add(sessionLifetime)}
	st.Sessions = append(st.Sessions, session{
		ID: hash(login.SessionID), Proof: hash(login.Proof), Key: key, Expires: login.Expires,
	})
	return login
}

// prune drops what is over.
func (s *Store) prune(st *state) {
	now := s.now()
	st.Sessions = slices.DeleteFunc(st.Sessions, func(se session) bool { return !now.Before(se.Expires) })
	st.Codes = slices.DeleteFunc(st.Codes, func(c loginCode) bool { return !now.Before(c.Expires) })
}

// dropGrants removes the sessions of one key.
func dropGrants(st *state, key []byte) {
	st.Sessions = slices.DeleteFunc(st.Sessions, func(se session) bool { return same(se.Key, key) })
}

func token() string { return base64.RawURLEncoding.EncodeToString(random()) }
