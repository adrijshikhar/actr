package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseEnvAndOutputFile(t *testing.T) {
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, "env")

	// Standard multiline and single line key-value pairs
	content := "KEY1=VAL1\nKEY2<<EOF\nline1\nline2\nEOF\nKEY3=VAL3\n"
	if err := os.WriteFile(envPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	vars, err := ParseCommandFile(envPath)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	if vars["KEY1"] != "VAL1" {
		t.Errorf("expected KEY1=VAL1, got: %s", vars["KEY1"])
	}
	if vars["KEY2"] != "line1\nline2" {
		t.Errorf("expected KEY2 to be 'line1\\nline2', got: %s", vars["KEY2"])
	}
	if vars["KEY3"] != "VAL3" {
		t.Errorf("expected KEY3=VAL3, got: %s", vars["KEY3"])
	}
}

func TestParseNonExistentFile(t *testing.T) {
	vars, err := ParseCommandFile("/non/existent/path/for/test")
	if err != nil {
		t.Fatalf("expected nil error for non-existent file, got: %v", err)
	}
	if len(vars) != 0 {
		t.Fatalf("expected empty map, got: %v", vars)
	}
}

func TestParseEnvAndOutputFileAliases(t *testing.T) {
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, "env")
	outPath := filepath.Join(tmpDir, "output")

	if err := os.WriteFile(envPath, []byte("A=1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(outPath, []byte("B=2\n"), 0644); err != nil {
		t.Fatal(err)
	}

	envVars, err := ParseEnvFile(envPath)
	if err != nil {
		t.Fatalf("ParseEnvFile failed: %v", err)
	}
	if envVars["A"] != "1" {
		t.Errorf("expected A=1, got: %s", envVars["A"])
	}

	outVars, err := ParseOutputFile(outPath)
	if err != nil {
		t.Fatalf("ParseOutputFile failed: %v", err)
	}
	if outVars["B"] != "2" {
		t.Errorf("expected B=2, got: %s", outVars["B"])
	}
}

func TestParsePathFile(t *testing.T) {
	tmpDir := t.TempDir()
	pathFile := filepath.Join(tmpDir, "path")

	content := "/usr/local/bin\n/opt/homebrew/bin\n\n/custom/bin\n"
	if err := os.WriteFile(pathFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	paths, err := ParsePathFile(pathFile)
	if err != nil {
		t.Fatalf("ParsePathFile failed: %v", err)
	}
	expected := []string{"/usr/local/bin", "/opt/homebrew/bin", "/custom/bin"}
	if len(paths) != len(expected) {
		t.Fatalf("expected %d paths, got %d: %v", len(expected), len(paths), paths)
	}
	for i, p := range expected {
		if paths[i] != p {
			t.Errorf("expected path[%d]=%s, got %s", i, p, paths[i])
		}
	}

	// Non-existent path file
	nonExistent, err := ParsePathFile("/non/existent/path")
	if err != nil {
		t.Fatalf("expected nil error for non-existent path file, got: %v", err)
	}
	if len(nonExistent) != 0 {
		t.Fatalf("expected empty slice, got: %v", nonExistent)
	}
}

func TestParseComplexDelimiters(t *testing.T) {
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, "env")

	content := "JSON_DATA<<ghadelimiter_unique123\n{\"foo\": \"bar\",\n\"num\": 123}\nghadelimiter_unique123\nEQUALS=foo=bar=baz\n"
	if err := os.WriteFile(envPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	vars, err := ParseCommandFile(envPath)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	expectedJSON := "{\"foo\": \"bar\",\n\"num\": 123}"
	if vars["JSON_DATA"] != expectedJSON {
		t.Errorf("expected JSON_DATA to be %q, got: %q", expectedJSON, vars["JSON_DATA"])
	}
	if vars["EQUALS"] != "foo=bar=baz" {
		t.Errorf("expected EQUALS to be 'foo=bar=baz', got: %q", vars["EQUALS"])
	}
}

func TestParsePreservesWhitespace(t *testing.T) {
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, "env")

	content := "KEY=  value with spaces  \n"
	if err := os.WriteFile(envPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	vars, err := ParseCommandFile(envPath)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	expected := "  value with spaces  "
	if vars["KEY"] != expected {
		t.Errorf("expected %q, got: %q", expected, vars["KEY"])
	}
}

func TestParseCommandFile_EqualsBeforeHeredoc(t *testing.T) {
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, "env")

	content := "CMD=cat <<EOF\nANOTHER=value\n"
	if err := os.WriteFile(envPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	vars, err := ParseCommandFile(envPath)
	if err != nil {
		t.Fatalf("parse failed: %v", err)
	}

	if vars["CMD"] != "cat <<EOF" {
		t.Errorf("expected CMD='cat <<EOF', got: %q", vars["CMD"])
	}
	if vars["ANOTHER"] != "value" {
		t.Errorf("expected ANOTHER='value', got: %q", vars["ANOTHER"])
	}
}

func TestParseCommandFile_LargeLine128KB(t *testing.T) {
	tmpDir := t.TempDir()
	envPath := filepath.Join(tmpDir, "env")

	largeVal := strings.Repeat("A", 128*1024)
	content := "LARGE_KEY=" + largeVal + "\n"
	if err := os.WriteFile(envPath, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	vars, err := ParseCommandFile(envPath)
	if err != nil {
		t.Fatalf("expected successful parse of 128KB line, got err: %v", err)
	}

	if len(vars["LARGE_KEY"]) != 128*1024 {
		t.Errorf("expected 128KB value length, got %d", len(vars["LARGE_KEY"]))
	}
}

func TestParsePathFile_LargeLine128KB(t *testing.T) {
	tmpDir := t.TempDir()
	pathFile := filepath.Join(tmpDir, "path")

	largePath := "/usr/local/" + strings.Repeat("a", 128*1024)
	content := largePath + "\n"
	if err := os.WriteFile(pathFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	paths, err := ParsePathFile(pathFile)
	if err != nil {
		t.Fatalf("expected successful parse of 128KB path, got err: %v", err)
	}

	if len(paths) != 1 || paths[0] != largePath {
		t.Errorf("expected 1 path with length %d, got %d", len(largePath), len(paths[0]))
	}
}

func TestParseCommandFile_RejectsUnterminatedHeredocAndEmptyKey(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "unterminated")
	require.NoError(t, os.WriteFile(p1, []byte("KEY<<EOF\nhello\n"), 0o600))
	_, err := ParseCommandFile(p1)
	require.Error(t, err)

	p2 := filepath.Join(dir, "emptykey")
	require.NoError(t, os.WriteFile(p2, []byte("=bad\r\nGOOD=val\r\n"), 0o600))
	m, err := ParseCommandFile(p2)
	require.NoError(t, err)
	assert.NotContains(t, m, "")
	assert.Equal(t, "val", m["GOOD"])

	p3 := filepath.Join(dir, "emptydelim")
	require.NoError(t, os.WriteFile(p3, []byte("KEY<<\nhello\n"), 0o600))
	_, err = ParseCommandFile(p3)
	require.Error(t, err)
}

func TestParseCommandFile_EnforcesCaps(t *testing.T) {
	dir := t.TempDir()

	// Entry cap
	pEntries := filepath.Join(dir, "entries")
	var b strings.Builder
	for i := 0; i <= maxCommandFileEntries; i++ {
		fmt.Fprintf(&b, "K%d=v\n", i)
	}
	require.NoError(t, os.WriteFile(pEntries, []byte(b.String()), 0o600))
	_, err := ParseCommandFile(pEntries)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "entry count")

	// Multiline value cap
	pMulti := filepath.Join(dir, "multi")
	hugeVal := "M<<EOF\n" + strings.Repeat("a", maxCommandValueBytes+10) + "\nEOF\n"
	require.NoError(t, os.WriteFile(pMulti, []byte(hugeVal), 0o600))
	_, err = ParseCommandFile(pMulti)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "multiline value")

	// Single-line value cap
	pSingle := filepath.Join(dir, "single")
	hugeSingle := "S=" + strings.Repeat("b", maxCommandValueBytes+1) + "\n"
	require.NoError(t, os.WriteFile(pSingle, []byte(hugeSingle), 0o600))
	_, err = ParseCommandFile(pSingle)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exceeds maximum size")
}

func TestParseCommandFile_ExactLimitUnterminatedAccepted(t *testing.T) {
	dir := t.TempDir()

	// Build a command file of exact maxCommandFileBytes with no trailing newline.
	line := "K=" + strings.Repeat("a", 1021) + "\n" // 1024 bytes per line
	fullLines := maxCommandFileBytes / len(line)
	var b strings.Builder
	b.Grow(maxCommandFileBytes)
	for i := 0; i < fullLines-1; i++ {
		b.WriteString(line)
	}
	rem := maxCommandFileBytes - b.Len()
	b.WriteString("L=")
	b.WriteString(strings.Repeat("z", rem-2))
	require.Equal(t, maxCommandFileBytes, b.Len())

	pExact := filepath.Join(dir, "exact")
	require.NoError(t, os.WriteFile(pExact, []byte(b.String()), 0o600))
	got, err := ParseCommandFile(pExact)
	require.NoError(t, err)
	assert.Len(t, got["L"], rem-2)

	// One byte over limit must still be rejected.
	pOver := filepath.Join(dir, "over")
	require.NoError(t, os.WriteFile(pOver, []byte(b.String()+"x"), 0o600))
	_, err = ParseCommandFile(pOver)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exceeds maximum size")
}

func TestParsePathFile_ExactLimitUnterminatedAccepted(t *testing.T) {
	dir := t.TempDir()

	line := "/" + strings.Repeat("p", 2046) + "\n" // 2048 bytes per line -> 5120 entries (< maxCommandFileEntries)
	fullLines := maxCommandFileBytes / len(line)
	var b strings.Builder
	b.Grow(maxCommandFileBytes)
	for i := 0; i < fullLines-1; i++ {
		b.WriteString(line)
	}
	rem := maxCommandFileBytes - b.Len()
	b.WriteByte('/')
	b.WriteString(strings.Repeat("q", rem-1))
	require.Equal(t, maxCommandFileBytes, b.Len())

	pExact := filepath.Join(dir, "path-exact")
	require.NoError(t, os.WriteFile(pExact, []byte(b.String()), 0o600))
	got, err := ParsePathFile(pExact)
	require.NoError(t, err)
	assert.Len(t, got, fullLines)
	assert.Len(t, got[len(got)-1], rem)

	// Single newline-free path line at exact maxCommandFileBytes must be accepted.
	pSingle := filepath.Join(dir, "path-single-exact")
	single := "/" + strings.Repeat("s", maxCommandFileBytes-1)
	require.NoError(t, os.WriteFile(pSingle, []byte(single), 0o600))
	gotSingle, err := ParsePathFile(pSingle)
	require.NoError(t, err)
	require.Len(t, gotSingle, 1)
	assert.Len(t, gotSingle[0], maxCommandFileBytes)

	// One byte over maxCommandFileBytes must still be rejected.
	pOver := filepath.Join(dir, "path-single-over")
	require.NoError(t, os.WriteFile(pOver, []byte(single+"x"), 0o600))
	_, err = ParsePathFile(pOver)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exceeds maximum size")
}
