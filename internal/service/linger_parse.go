package service

import (
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// parseLinger runs "loginctl show-user": stdout is the answer, stderr only explains a failure.
func parseLinger(cmd *exec.Cmd) (bool, error) {
	out, err := cmd.Output()
	var exitErr *exec.ExitError
	stderr := ""
	if errors.As(err, &exitErr) {
		stderr = strings.TrimSpace(string(exitErr.Stderr))
	}
	switch {
	case strings.Contains(stderr, "not logged in or lingering"):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("loginctl show-user: %s: %w", stderr, err)
	}
	return strings.TrimSpace(string(out)) == "yes", nil
}
