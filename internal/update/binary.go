package update

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxDownload    = 200 << 20
	versionTimeout = 10 * time.Second
	brewTimeout    = 10 * time.Minute
	backupName     = ".actr.old"
)

// download puts the checked program of a release into a temporary file beside the old one.
func (m *Manager) download(ctx context.Context, version string) (string, error) {
	dir := filepath.Dir(m.cfg.Executable)
	name := fmt.Sprintf("actr_%s_%s_%s.tar.gz", version, m.cfg.GOOS, m.cfg.GOARCH)
	base := m.downloadBase + "/v" + version + "/"

	want, err := m.checksum(ctx, base+"checksums.txt", name)
	if err != nil {
		return "", err
	}
	body, err := m.get(ctx, base+name)
	if err != nil {
		return "", err
	}
	defer func() { _ = body.Close() }()
	sum := sha256.New()
	archive, err := writeTemp(dir, io.TeeReader(body, sum))
	if err != nil {
		return "", err
	}
	defer removeQuiet(archive)
	if hex.EncodeToString(sum.Sum(nil)) != want {
		return "", errors.New("checksum of the download does not match")
	}
	return extract(archive, dir)
}

// checksum returns the sum from the one line that names the file.
func (m *Manager) checksum(ctx context.Context, url, name string) (string, error) {
	body, err := m.get(ctx, url)
	if err != nil {
		return "", err
	}
	defer func() { _ = body.Close() }()
	data, err := io.ReadAll(io.LimitReader(body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("read checksums: %w", err)
	}
	var sums []string
	for line := range strings.Lines(string(data)) {
		if f := strings.Fields(line); len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			sums = append(sums, strings.ToLower(f[0]))
		}
	}
	if len(sums) != 1 {
		return "", fmt.Errorf("checksum file has %d lines for %s", len(sums), name)
	}
	return sums[0], nil
}

func writeTemp(dir string, r io.Reader) (path string, err error) {
	f, err := os.CreateTemp(dir, ".actr.download-*")
	if err != nil {
		return "", fmt.Errorf("create temporary file: %w", err)
	}
	defer func() {
		if closeErr := f.Close(); err == nil && closeErr != nil {
			err = fmt.Errorf("close temporary file: %w", closeErr)
		}
		if err != nil {
			removeQuiet(f.Name())
			path = ""
		}
	}()
	n, err := io.Copy(f, io.LimitReader(r, maxDownload+1))
	if err != nil {
		return "", fmt.Errorf("write temporary file: %w", err)
	}
	if n > maxDownload {
		return "", errors.New("download is too large")
	}
	if err := f.Sync(); err != nil {
		return "", fmt.Errorf("sync temporary file: %w", err)
	}
	return f.Name(), nil
}

// extract takes only the regular file "actr" and reads the archive to its end, so a cut one fails.
func extract(archive, dir string) (program string, err error) {
	f, err := os.Open(archive)
	if err != nil {
		return "", fmt.Errorf("open archive: %w", err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return "", fmt.Errorf("read archive: %w", err)
	}
	defer func() {
		if err != nil && program != "" {
			removeQuiet(program)
			program = ""
		}
	}()
	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return program, fmt.Errorf("read archive: %w", err)
		}
		if header.Name != "actr" || header.Typeflag != tar.TypeReg {
			continue
		}
		if program != "" {
			return program, errors.New("archive holds two programs")
		}
		if program, err = writeTemp(dir, tr); err != nil {
			return "", err
		}
	}
	if _, err := io.Copy(io.Discard, io.LimitReader(gz, maxDownload)); err != nil {
		return program, fmt.Errorf("read archive: %w", err)
	}
	if program == "" {
		return "", errors.New("archive holds no program")
	}
	if err := os.Chmod(program, 0o755); err != nil {
		return program, fmt.Errorf("make program executable: %w", err)
	}
	return program, nil
}

// versionOf returns the version that a program prints, without its v.
func (m *Manager) versionOf(ctx context.Context, program string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	out, err := m.cfg.Run(ctx, program, "--version")
	if err != nil {
		return "", fmt.Errorf("run the new program: %w", err)
	}
	fields := strings.Fields(string(out))
	if len(fields) == 0 {
		return "", errors.New("the new program printed no version")
	}
	return trimV(fields[len(fields)-1]), nil
}

// replace keeps the old program beside the new one and then renames the new one over it.
// keep leaves a backup of a failed update in place: target is then not the program that worked.
func replace(program, target string, keep bool) (backup string, err error) {
	backup = filepath.Join(filepath.Dir(target), backupName)
	if _, statErr := os.Stat(backup); !keep || statErr != nil {
		keep = false
		removeQuiet(backup)
		if err := os.Link(target, backup); err != nil {
			if err := copyProgram(target, backup); err != nil {
				return "", err
			}
		}
	}
	if err := os.Rename(program, target); err != nil {
		if !keep {
			removeQuiet(backup)
		}
		return "", fmt.Errorf("replace program: %w", err)
	}
	return backup, nil
}

// copyProgram is for file systems without hard links.
func copyProgram(from, to string) error {
	src, err := os.Open(from)
	if err != nil {
		return fmt.Errorf("open old program: %w", err)
	}
	defer func() { _ = src.Close() }()
	tmp, err := writeTemp(filepath.Dir(to), src)
	if err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		removeQuiet(tmp)
		return fmt.Errorf("keep old program: %w", err)
	}
	if err := os.Rename(tmp, to); err != nil {
		removeQuiet(tmp)
		return fmt.Errorf("keep old program: %w", err)
	}
	return nil
}
