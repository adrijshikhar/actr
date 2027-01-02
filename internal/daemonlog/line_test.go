package daemonlog

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const stamp = "time=2027-01-02T10:11:12.123+05:30 "

func TestParseLine(t *testing.T) {
	const at = "2027-01-02T10:11:12.123+05:30"
	tests := []struct {
		name, line string
		want       Entry
		ok         bool
	}{
		{"info", stamp + `level=INFO msg="Daemon started" version=1.2 path="/a b"`, Entry{Time: at, Level: "info", Message: "Daemon started", Fields: `version=1.2 path="/a b"`}, true},
		{"debug is info", stamp + `level=DEBUG msg=poll`, Entry{Time: at, Level: "info", Message: "poll"}, true},
		{"warn", stamp + `level=WARN msg="a \"b\""`, Entry{Time: at, Level: "warning", Message: `a "b"`}, true},
		{"error offset", stamp + `level=ERROR+4 msg=x`, Entry{Time: at, Level: "error", Message: "x"}, true},
		{"svlogd stamp", "2027-01-02_04:41:12.12345 " + stamp + `level=INFO msg=x`, Entry{Time: at, Level: "info", Message: "x"}, true},
		{"colour", "\x1b[31m" + stamp + "level=ERROR msg=x\x1b[0m", Entry{Time: at, Level: "error", Message: "x"}, true},
		{"panic", "panic: boom", Entry{Message: "panic: boom"}, true},
		{"stack", "\t/a/b.go:12 +0x1", Entry{Message: "\t/a/b.go:12 +0x1"}, true},
		{"signal", "[signal SIGSEGV: segmentation violation]", Entry{Message: "[signal SIGSEGV: segmentation violation]"}, true},
		{"job", "[build] compiling", Entry{}, false},
		{"coloured job", "\x1b[36m[build]\x1b[0m compiling", Entry{}, false},
		{"svlogd job", "2027-01-02_04:41:12.12345 [build] x", Entry{}, false},
		{"blank", "   ", Entry{}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := parseLine([]byte(test.line), nil)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.want, got)
		})
	}
}

func TestParseLineMasksSecrets(t *testing.T) {
	const jwt = "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxIn0.sIgNaTuRe"
	secrets := []string{
		"ghp_SECRET1", "gho_SECRET1", "ghs_SECRET1", "ghu_SECRET1", "ghr_SECRET1", "github_pat_SECRET_1", jwt,
		"Bearer SECRET1", "Authorization: token SECRET1", "Authorization: Basic SECRET1", "token=SECRET1",
		`password="SECRET1 two"`, "client_secret=SECRET1", `{"access_token":"SECRET1"}`, "https://user:SECRET1@github.com/x",
		"https://SECRET1@github.com/x", `vault-SECRET1"quoted`,
	}
	mask := func(s string) string { return strings.ReplaceAll(s, `vault-SECRET1"quoted`, "***") }
	for _, secret := range secrets {
		quoted := strings.ReplaceAll(secret, `"`, `\"`)
		for _, line := range []string{
			stamp + `level=INFO msg="got ` + quoted + `" error="bad ` + quoted + `"`,
			"panic: " + secret,
		} {
			got, _ := parseLine([]byte(line), mask)
			out := got.Message + " " + got.Fields
			assert.NotContains(t, out, "SECRET", line)
			assert.NotContains(t, out, "sIgNaTuRe", line)
			assert.Contains(t, out, "***", line)
		}
	}
	got, _ := parseLine([]byte(stamp+`level=INFO msg=x token=abc Password="a b" token_expiry=5m`), nil)
	assert.Equal(t, `token=*** Password=*** token_expiry=5m`, got.Fields)
	got, _ = parseLine([]byte(stamp+`level=ERROR msg="failed to refresh token: context deadline exceeded"`), nil)
	assert.Equal(t, "failed to refresh token: context deadline exceeded", got.Message)
}
