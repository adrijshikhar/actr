// Package daemonlog reads the daemon's own log file, without job output, for the web dashboard.
package daemonlog

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Entry is one daemon line with secrets masked. ID is the opaque position of the line.
type Entry struct {
	ID      int64  `json:"id"`
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
	Fields  string `json:"fields"`
}

var (
	ansiCodes   = regexp.MustCompile(`\x1b(\[[0-?]*[ -/]*[@-~]|\][^\x07\x1b]*(\x07|\x1b\\)|.)`)
	svlogdStamp = regexp.MustCompile(`^\d{4}-\d\d-\d\d_\d\d:\d\d:\d\d(\.\d+)? `)
	secretKey   = regexp.MustCompile(`(?i)(token|password|passwd|secret|authorization|cookie|api_?key)$`)
	// Each pattern keeps its first group and replaces the rest with ***.
	secretPatterns = []*regexp.Regexp{
		regexp.MustCompile(`()(?:gh[pousr]_|github_pat_)[A-Za-z0-9_]+`),
		regexp.MustCompile(`()eyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]*)?`),
		regexp.MustCompile(`(?i)(authorization["']?\s*[:=]\s*["']?)(?:(?:bearer|basic|token)\s+)?[^\s"',;]+`),
		regexp.MustCompile(`(?i)(\bbearer\s+)[^\s"',;]+`),
		regexp.MustCompile(`(?i)((?:token|password|passwd|secret|api_?key)(?:=|["']\s*:\s*))(?:"(?:[^"\\]|\\.)*"?|'[^']*'?|[^\s&"',;]+)`),
	}
	urlCredentials = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/\s"']+@`)
)

func maskText(text string, known func(string) string) string {
	if known != nil {
		text = known(text)
	}
	text = urlCredentials.ReplaceAllString(text, "${1}***@")
	for _, pattern := range secretPatterns {
		text = pattern.ReplaceAllString(text, "${1}***")
	}
	return text
}

// parseLine returns false for blank lines and job output.
func parseLine(raw []byte, known func(string) string) (Entry, bool) {
	if bytes.IndexByte(raw, 0x1b) >= 0 {
		raw = ansiCodes.ReplaceAll(raw, nil)
	}
	// A writer without append mode leaves NUL bytes behind after a truncation.
	raw = bytes.TrimRight(bytes.TrimLeft(raw, "\x00"), "\r")
	if len(raw) > 19 && raw[4] == '-' && raw[10] == '_' {
		raw = raw[len(svlogdStamp.Find(raw)):]
	}
	// "[signal " is part of a Go panic, not a job name.
	job := len(raw) > 0 && raw[0] == '[' && !bytes.HasPrefix(raw, []byte("[signal "))
	if job || len(bytes.TrimSpace(raw)) == 0 {
		return Entry{}, false
	}
	text := strings.ToValidUTF8(string(raw), "\uFFFD")
	if entry, ok := parseSlog(text, known); ok {
		return entry, true
	}
	return Entry{Message: maskText(text, known)}, true
}

func parseSlog(text string, known func(string) string) (Entry, bool) {
	if !strings.HasPrefix(text, "time=") {
		return Entry{}, false
	}
	var entry Entry
	var fields []string
	for rest := text; rest != ""; rest = strings.TrimLeft(rest, " ") {
		token := rest
		key, value, after, ok := nextField(rest)
		if !ok {
			fields = append(fields, maskText(rest, known))
			break
		}
		token, rest = token[:len(token)-len(after)], after
		switch key {
		case "time":
			if _, err := time.Parse(time.RFC3339Nano, value); err == nil {
				entry.Time = value
			}
		case "level":
			entry.Level = levelName(value)
		case "msg":
			entry.Message = maskText(value, known)
		default:
			fields = append(fields, maskField(key, value, token, known))
		}
	}
	entry.Fields = strings.Join(fields, " ")
	return entry, entry.Level != ""
}

// nextField splits one key=value off the front. A quoted value that was cut keeps what is there.
func nextField(text string) (key, value, rest string, ok bool) {
	if quoted, err := strconv.QuotedPrefix(text); err == nil && strings.HasPrefix(text[len(quoted):], "=") {
		key, _ = strconv.Unquote(quoted)
		text = text[len(quoted)+1:]
	} else if key, text, ok = strings.Cut(text, "="); !ok || strings.Contains(key, " ") {
		return "", "", "", false
	}
	if quoted, err := strconv.QuotedPrefix(text); err == nil {
		value, _ = strconv.Unquote(quoted)
		return key, value, text[len(quoted):], true
	}
	if strings.HasPrefix(text, `"`) {
		return key, text[1:], "", true
	}
	value, _, _ = strings.Cut(text, " ")
	return key, value, text[len(value):], true
}

// maskField checks the decoded value, so that quoting cannot hide a secret.
func maskField(key, value, token string, known func(string) string) string {
	if secretKey.MatchString(key) {
		return key + "=***"
	}
	if masked := maskText(value, known); masked != value {
		return key + "=" + strconv.Quote(masked)
	}
	return maskText(token, known)
}

func levelName(value string) string {
	name, _, _ := strings.Cut(strings.ReplaceAll(value, "-", "+"), "+")
	switch name {
	case "DEBUG", "INFO":
		return "info"
	case "WARN":
		return "warning"
	case "ERROR":
		return "error"
	}
	return ""
}
