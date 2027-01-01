package engine

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	maxCommandFileBytes   = 10 * 1024 * 1024 // 10 MiB
	maxCommandFileEntries = 10000
	maxCommandValueBytes  = 1 * 1024 * 1024 // 1 MiB
)

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// ParseCommandFile parses a GitHub Actions command file containing key-value pairs
// in single-line (KEY=VAL) or multiline (KEY<<DELIMITER\n...\nDELIMITER) format.
func ParseCommandFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	defer func() { _ = file.Close() }()

	if info, err := file.Stat(); err == nil && info.Mode().IsRegular() && info.Size() > maxCommandFileBytes {
		return nil, fmt.Errorf("command file exceeds maximum size of %d bytes", maxCommandFileBytes)
	}

	results := make(map[string]string)
	counter := &countingReader{r: io.LimitReader(file, maxCommandFileBytes+1)}
	scanner := bufio.NewScanner(counter)
	// Allow one extra byte beyond maxCommandFileBytes so an exact-limit, newline-free file
	// is accepted rather than tripping bufio.Scanner's ErrTooLong guard; countingReader
	// enforces the exact maxCommandFileBytes cap.
	scanner.Buffer(make([]byte, 64*1024), maxCommandFileBytes+1)

	var currentKey, delimiter string
	var multiLine strings.Builder
	inMultiLine := false

	for scanner.Scan() {
		if counter.n > maxCommandFileBytes {
			return nil, fmt.Errorf("command file exceeds maximum size of %d bytes", maxCommandFileBytes)
		}
		rawLine := scanner.Text()
		line := strings.TrimRight(rawLine, "\r")
		if inMultiLine {
			if line == delimiter {
				if _, exists := results[currentKey]; !exists && len(results) >= maxCommandFileEntries {
					return nil, fmt.Errorf("command file exceeds maximum entry count of %d", maxCommandFileEntries)
				}
				results[currentKey] = strings.TrimSuffix(multiLine.String(), "\n")
				inMultiLine = false
				multiLine.Reset()
			} else {
				if multiLine.Len()+len(line)+1 > maxCommandValueBytes {
					return nil, fmt.Errorf("multiline value for key %q exceeds maximum size of %d bytes", currentKey, maxCommandValueBytes)
				}
				multiLine.WriteString(line + "\n")
			}
			continue
		}

		heredocIdx := strings.Index(line, "<<")
		eqIdx := strings.Index(line, "=")

		if heredocIdx != -1 && (eqIdx == -1 || heredocIdx < eqIdx) {
			currentKey = strings.TrimSpace(line[:heredocIdx])
			if currentKey == "" {
				continue
			}
			delimiter = strings.TrimSpace(line[heredocIdx+2:])
			if delimiter == "" {
				return nil, fmt.Errorf("empty heredoc delimiter for key %q", currentKey)
			}
			inMultiLine = true
			continue
		}

		if eqIdx != -1 {
			k := strings.TrimSpace(line[:eqIdx])
			if k == "" {
				continue
			}
			if _, exists := results[k]; !exists && len(results) >= maxCommandFileEntries {
				return nil, fmt.Errorf("command file exceeds maximum entry count of %d", maxCommandFileEntries)
			}
			v := line[eqIdx+1:]
			if len(v) > maxCommandValueBytes {
				return nil, fmt.Errorf("value for key %q exceeds maximum size of %d bytes", k, maxCommandValueBytes)
			}
			results[k] = v
		}
	}

	if counter.n > maxCommandFileBytes {
		return nil, fmt.Errorf("command file exceeds maximum size of %d bytes", maxCommandFileBytes)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	if inMultiLine {
		return nil, fmt.Errorf("unterminated heredoc delimiter %q for key %q", delimiter, currentKey)
	}

	return results, nil
}

// ParseEnvFile parses a file pointed to by $GITHUB_ENV.
func ParseEnvFile(path string) (map[string]string, error) {
	return ParseCommandFile(path)
}

// ParseOutputFile parses a file pointed to by $GITHUB_OUTPUT.
func ParseOutputFile(path string) (map[string]string, error) {
	return ParseCommandFile(path)
}

// ParseEnvAndOutputFile parses a file pointed to by $GITHUB_ENV or $GITHUB_OUTPUT.
func ParseEnvAndOutputFile(path string) (map[string]string, error) {
	return ParseCommandFile(path)
}

// ParsePathFile parses a file pointed to by $GITHUB_PATH where each line is a directory path.
func ParsePathFile(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	defer func() { _ = file.Close() }()

	if info, err := file.Stat(); err == nil && info.Mode().IsRegular() && info.Size() > maxCommandFileBytes {
		return nil, fmt.Errorf("path file exceeds maximum size of %d bytes", maxCommandFileBytes)
	}

	var paths []string
	counter := &countingReader{r: io.LimitReader(file, maxCommandFileBytes+1)}
	scanner := bufio.NewScanner(counter)
	// Allow one extra byte beyond maxCommandFileBytes so an exact-limit, newline-free file
	// is accepted rather than tripping bufio.Scanner's ErrTooLong guard; countingReader
	// enforces the exact maxCommandFileBytes cap.
	scanner.Buffer(make([]byte, 64*1024), maxCommandFileBytes+1)
	for scanner.Scan() {
		if counter.n > maxCommandFileBytes {
			return nil, fmt.Errorf("path file exceeds maximum size of %d bytes", maxCommandFileBytes)
		}
		rawLine := scanner.Text()
		line := strings.TrimSpace(rawLine)
		if line != "" {
			if len(paths) >= maxCommandFileEntries {
				return nil, fmt.Errorf("path file exceeds maximum entry count of %d", maxCommandFileEntries)
			}
			paths = append(paths, line)
		}
	}

	if counter.n > maxCommandFileBytes {
		return nil, fmt.Errorf("path file exceeds maximum size of %d bytes", maxCommandFileBytes)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return paths, nil
}
