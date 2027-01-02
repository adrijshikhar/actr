//go:build windows

package main

import "errors"

// execProgram is never reached: Windows installations cannot update themselves.
func execProgram(string, []string, []string) error {
	return errors.New("restart is not supported on Windows")
}
