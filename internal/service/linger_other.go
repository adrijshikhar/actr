//go:build !linux || android

package service

import "context"

// Linger reports enabled: only systemd stops a user's services at logout.
func Linger(context.Context) (username string, enabled bool, err error) {
	return "", true, nil
}
