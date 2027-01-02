package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	releasesURL  = "https://github.com/adrijshikhar/actr/releases"
	latestURL    = "https://api.github.com/repos/adrijshikhar/actr/releases/latest"
	downloadBase = releasesURL + "/download"

	curlCommand = "curl -fsSL https://raw.githubusercontent.com/adrijshikhar/actr/main/install.sh | sh"
)

var versionPattern = regexp.MustCompile(`^v?(\d{1,9})\.(\d{1,9})\.(\d{1,9})$`)

func trimV(s string) string { return strings.TrimPrefix(s, "v") }

func parseVersion(s string) ([]int, bool) {
	match := versionPattern.FindStringSubmatch(s)
	if match == nil {
		return nil, false
	}
	parts := make([]int, 3)
	for i := range parts {
		parts[i], _ = strconv.Atoi(match[i+1]) // at most nine digits
	}
	return parts, true
}

func newer(latest, current string) bool {
	l, lok := parseVersion(latest)
	c, cok := parseVersion(current)
	return lok && cok && slices.Compare(l, c) > 0
}

// installation says how this program was installed.
type installation struct {
	brew    string // path of brew; empty when the file itself is replaced
	cask    bool
	program string // what runs after the update
	blocked string
	command string
}

func detect(cfg Config) installation {
	inst := installation{program: cfg.Executable, command: curlCommand}
	_, versionOK := parseVersion(cfg.Version)
	supported := cfg.GOOS == "darwin" || cfg.GOOS == "linux" || cfg.GOOS == "android"
	path := filepath.ToSlash(cfg.Executable)
	for marker, cask := range map[string]bool{"/Caskroom/actr/": true, "/Cellar/actr/": false} {
		if prefix, _, found := strings.Cut(path, marker); found {
			inst.brew = filepath.Join(prefix, "bin", "brew")
			inst.program = filepath.Join(prefix, "bin", "actr")
			inst.cask = cask
			inst.command = "brew upgrade actr"
			if cask {
				inst.command = "brew upgrade --cask actr"
			}
		}
	}
	switch {
	// Termux can report the Android linker as the program; that file must never be replaced.
	case !supported || strings.HasPrefix(filepath.Base(path), "linker"):
		inst.blocked, inst.command = "unsupported", ""
	case !versionOK || cfg.Development:
		inst.blocked = "development"
	case inst.brew == "" && !writableDir(filepath.Dir(cfg.Executable)):
		inst.blocked = "not_writable"
	}
	return inst
}

func writableDir(dir string) bool {
	f, err := os.CreateTemp(dir, ".actr.write-*")
	if err != nil {
		return false
	}
	_ = f.Close()
	return os.Remove(f.Name()) == nil
}

// get sends nothing about this computer but the name of the program.
func (m *Manager) get(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("User-Agent", "actr")
	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request release: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("request release: status %d", resp.StatusCode)
	}
	return resp.Body, nil
}

// fetchLatest returns the newest release without its v, or "" when its tag is not a version.
func (m *Manager) fetchLatest(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	body, err := m.get(ctx, m.latestURL)
	if err != nil {
		return "", err
	}
	defer func() { _ = body.Close() }()
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(body, 1<<20)).Decode(&release); err != nil {
		return "", fmt.Errorf("decode release: %w", err)
	}
	if _, ok := parseVersion(release.Tag); !ok || !strings.HasPrefix(release.Tag, "v") {
		return "", nil
	}
	return trimV(release.Tag), nil
}
