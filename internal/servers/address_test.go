package servers

import (
	"strings"
	"testing"
)

func TestParseAddress(t *testing.T) {
	good := map[string]string{
		"192.168.1.20":                  "http://192.168.1.20:18490",
		"192.168.1.20:80":               "http://192.168.1.20:80",
		"my-server.example":             "http://my-server.example:18490",
		"[fd7a::1]":                     "http://[fd7a::1]:18490",
		"[fd7a::1]:80":                  "http://[fd7a::1]:80",
		"https://my-server.example":     "https://my-server.example",
		"http://192.168.1.20":           "http://192.168.1.20",
		"  http://192.168.1.20:18490/ ": "http://192.168.1.20:18490",
		"192.168.1.20/":                 "http://192.168.1.20:18490",
	}
	for raw, want := range good {
		got, err := ParseAddress(raw)
		if err != nil || got != want {
			t.Errorf("ParseAddress(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}

	bad := []string{
		"", "   ", "https://", "ftp://x", "http://u:secret@x", "u:secret@x",
		"http://x/history", "http://x/?server=a", "http://x?", "http://x#a", "http://x#",
		"http://:80", "x:99999", "x:0", "x:abc", "fd7a::1", "a b",
	}
	for _, raw := range bad {
		got, err := ParseAddress(raw)
		if err == nil {
			t.Errorf("ParseAddress(%q) = %q, want an error", raw, got)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("error shows the password: %v", err)
		}
	}
}
