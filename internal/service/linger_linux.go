//go:build linux && !android

package service

import (
	"context"
	"fmt"
	"os/user"
)

// Linger reports whether the user's services keep running after logout.
func Linger(ctx context.Context) (username string, enabled bool, err error) {
	u, err := user.Current()
	if err != nil {
		return "", false, fmt.Errorf("find current user: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, defaultCommandTimeout)
	defer cancel()
	enabled, err = parseLinger(execCommand(ctx, "loginctl", "show-user", u.Username, "--property=Linger", "--value"))
	return u.Username, enabled, err
}
