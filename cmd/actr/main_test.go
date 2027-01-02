package main

import (
	"fmt"
	"os"
	"testing"
)

// A command without --config-dir must never reach the real ~/.actr.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "actr-test-*")
	if err == nil {
		err = os.Setenv("ACTR_CONFIG_DIR", dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}
