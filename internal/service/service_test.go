package service

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestServiceManifestGeneration(t *testing.T) {
	manifest := GenerateDarwinPlist("/usr/local/bin/actr", "/Users/user/.actr")
	if !strings.Contains(manifest, "com.github.actr") || !strings.Contains(manifest, "/usr/local/bin/actr") || !strings.Contains(manifest, "--config-dir") {
		t.Fatalf("invalid launchd plist: %s", manifest)
	}
	if !strings.Contains(manifest, "<key>ProcessType</key>\n    <string>Standard</string>") {
		t.Fatalf("expected ProcessType Standard in launchd plist: %s", manifest)
	}
	if !strings.Contains(manifest, "<key>Nice</key>\n    <integer>0</integer>") {
		t.Fatalf("expected Nice 0 in launchd plist: %s", manifest)
	}

	if !strings.Contains(manifest, "<key>ExitTimeOut</key>\n    <integer>35</integer>") {
		t.Fatalf("expected launchd to allow 35 seconds before killing the runner: %s", manifest)
	}

	unit := GenerateLinuxUnit("/usr/local/bin/actr", "/home/user/.actr")
	if !strings.Contains(unit, "[Service]") || !strings.Contains(unit, "/usr/local/bin/actr") || !strings.Contains(unit, "--config-dir") {
		t.Fatalf("invalid systemd unit: %s", unit)
	}
}

func TestServiceTemplates_EscapeSpecialCharactersAndSpaces(t *testing.T) {
	plist := GenerateDarwinPlist("/opt/dir & <actr>/actr", "/tmp/work<bad>")
	if !strings.Contains(plist, "&lt;actr&gt;") || !strings.Contains(plist, "&amp;") || strings.Contains(plist, "<bad>") {
		t.Errorf("expected XML escaping in plist, got: %s", plist)
	}

	unit := GenerateLinuxUnit(`/opt/my dir/actr`, `/var/lib/actr%h`+"\nExecStartPre=/bin/evil")
	if !strings.Contains(unit, `"/opt/my dir/actr"`) || !strings.Contains(unit, `%%h`) || strings.Contains(unit, "\nExecStartPre=/bin/evil") {
		t.Errorf("expected escaping and newline stripping in systemd unit, got: %s", unit)
	}
}

func TestResolveBinPath(t *testing.T) {
	path, err := resolveBinPath("/custom/bin/actr")
	if err != nil || path != "/custom/bin/actr" {
		t.Fatalf("expected /custom/bin/actr, got %s (err: %v)", path, err)
	}

	relPath, err := resolveBinPath("./bin/actr")
	if err != nil || !filepath.IsAbs(relPath) {
		t.Fatalf("expected absolute path for relative input, got %s (err: %v)", relPath, err)
	}

	autoPath, err := resolveBinPath("")
	if err != nil || autoPath == "" || !filepath.IsAbs(autoPath) {
		t.Fatalf("expected resolved autoPath, got %s (err: %v)", autoPath, err)
	}
}

func TestConfigDirOfServiceFile(t *testing.T) {
	for _, dir := range []string{"/home/u/.actr", `/tmp/a b/it's "x" & <y> $HOME 100% back\slash`} {
		for name, got := range map[string]string{
			"darwin": darwinPlistConfigDir(GenerateDarwinPlist("/bin/actr", dir)),
			"linux":  linuxUnitConfigDir(GenerateLinuxUnit("/bin/actr", dir)),
			"termux": termuxRunConfigDir(GenerateTermuxRunnerRunScript("/bin/actr", dir)),
		} {
			if got != dir {
				t.Errorf("%s: got %q, want %q", name, got, dir)
			}
		}
	}
	if got := darwinPlistConfigDir("junk") + linuxUnitConfigDir("junk") + termuxRunConfigDir("junk"); got != "" {
		t.Errorf("unknown file must give nothing, got %q", got)
	}
}
