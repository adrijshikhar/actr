package main

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/adrijshikhar/actr/internal/config"
)

// keepWebConfig returns a function that puts web.yaml back as it is now.
func keepWebConfig(cfgDir string) (restore func() error, err error) {
	path := filepath.Join(cfgDir, config.WebConfigFile)
	old, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return func() error {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return nil
		}, nil
	}
	if err != nil {
		return nil, err
	}
	return func() error { return config.WriteFileAtomic(path, old, 0o600) }, nil
}
