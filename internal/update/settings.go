package update

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/adrijshikhar/actr/internal/web"
)

const settingsFile = "update.json"

type settings struct {
	Policy    web.UpdatePolicy `json:"policy"`
	CheckedAt *time.Time       `json:"checked_at,omitempty"`
	Latest    string           `json:"latest,omitempty"`
	// ByHandSince is set when a daemon outside the service still runs the old program.
	ByHandSince *time.Time `json:"restart_by_hand_since,omitempty"`
}

func validPolicy(p web.UpdatePolicy) bool {
	return p == web.UpdateAsk || p == web.UpdateIdle || p == web.UpdateNightly
}

// loadSettings treats a missing or broken file as empty.
func loadSettings(path string) settings {
	var s settings
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &s) != nil {
		s = settings{}
	}
	if !validPolicy(s.Policy) {
		s.Policy = web.UpdateAsk
	}
	if _, ok := parseVersion(s.Latest); !ok {
		s.Latest = ""
	}
	return s
}

// save writes through a temporary file, which os.CreateTemp makes with mode 0600.
func (s settings) save(path string) error {
	data, err := json.Marshal(s)
	if err != nil {
		return fmt.Errorf("encode update settings: %w", err)
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".update-*.json")
	if err != nil {
		return fmt.Errorf("create update settings: %w", err)
	}
	defer func() { _ = os.Remove(f.Name()) }() // gone already after the rename
	_, writeErr := f.Write(data)
	if err := f.Close(); writeErr == nil {
		writeErr = err
	}
	if writeErr != nil {
		return fmt.Errorf("write update settings: %w", writeErr)
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return fmt.Errorf("replace update settings: %w", err)
	}
	return nil
}
