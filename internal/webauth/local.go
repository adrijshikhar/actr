package webauth

// NewLocalCode makes a one-time admin login code for a browser on this computer.
// It belongs to no access key, so a store with NoLocal set refuses it.
func (s *Store) NewLocalCode() (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	code := token()
	err := s.modify(func(st *state) error {
		st.Codes = append(st.Codes, loginCode{Code: hash(code), Local: true, Expires: s.now().Add(codeLifetime)})
		return nil
	})
	if err != nil {
		return "", err
	}
	return code, nil
}
