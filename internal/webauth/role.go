package webauth

import "fmt"

// Role says what a key may do.
type Role string

const (
	Observer Role = "observer"
	Admin    Role = "admin"
)

var roleRank = map[Role]int{Observer: 1, Admin: 2}

// ParseRole reads a role name.
func ParseRole(s string) (Role, error) {
	if r := Role(s); roleRank[r] > 0 {
		return r, nil
	}
	return "", fmt.Errorf("invalid role %q: use %q or %q", s, Observer, Admin)
}

// Allows reports whether r is enough for min; "" asks for any valid role.
func (r Role) Allows(min Role) bool {
	if roleRank[r] == 0 {
		return false
	}
	return min == "" || (roleRank[min] > 0 && roleRank[r] >= roleRank[min])
}
