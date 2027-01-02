//go:build linux && !android

package service

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"os/user"
	"strings"
)

// Linger reports whether the user's services keep running after logout.
func Linger(ctx context.Context) (username string, enabled bool, err error) {
	u, err := user.Current()
	if err != nil {
		return "", false, fmt.Errorf("find current user: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, defaultCommandTimeout)
	defer cancel()
	out, err := execCommand(ctx, "loginctl", "show-user", u.Username, "--property=Linger", "--value").CombinedOutput()
	text := strings.TrimSpace(string(out))
	switch {
	case errors.Is(err, exec.ErrNotFound):
		return u.Username, true, nil
	case strings.Contains(text, "not logged in or lingering"):
		return u.Username, false, nil
	case err != nil:
		return u.Username, false, fmt.Errorf("loginctl show-user: %s: %w", text, err)
	}
	return u.Username, text == "yes", nil
}
