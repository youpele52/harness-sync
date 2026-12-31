package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const sampleBundle = `<?xml version="1.0"?><plist version="1.0"><dict>
 <key>CFBundleIdentifier</key><string>fixture.opencode</string>
 <key>Nested</key><dict><key>CFBundleIdentifier</key><string>ignore</string></dict>
 <key>CFBundleExecutable</key><string>OpenCode</string>
 <key>CFBundleShortVersionString</key><string>1.0</string>
</dict></plist>`

func TestPassiveDesktopCandidates(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("USERPROFILE", base)
	t.Setenv("PATH", "")
	t.Setenv("XDG_CONFIG_HOME", base)
	dir := filepath.Join(base, "apps")
	marker := filepath.Join(base, "launched")
	samples := map[string]struct{ path, data string }{
		"darwin":  {"OpenCode.app/Contents/Info.plist", sampleBundle},
		"linux":   {"opencode.desktop", "[Desktop Entry]\nType=Application\nName=OpenCode\nExec=touch " + marker + "\n"},
		"windows": {"OpenCode/OpenCode.exe", "MZfixture"},
	}
	for platform, sample := range samples {
		path := filepath.Join(dir, sample.path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(sample.data), 0600); err != nil {
			t.Fatal(err)
		}
		d := detection{Name: "opencode"}
		found, unknown := desktopEvidence(&d, platform, []string{dir})
		if !found || unknown || len(d.Evidence) != 1 || !strings.Contains(d.Evidence[0], "unverified") {
			t.Fatal(d)
		}
	}
	if _, ok := samples[runtime.GOOS]; !ok {
		t.Skip("no native desktop layout")
	}
	var out, stderr bytes.Buffer
	if code := detectWithDesktop([]string{"--json"}, &out, &stderr, func(string) []string { return []string{dir} }); code != 0 {
		t.Fatal(code, stderr.String())
	}
	var r detectionReport
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	item := r.Harnesses[0]
	if item.DiscoveryStatus != "unverified" || item.Capabilities[0].Status != "not_checked" || item.InstallationVerification.Status != "not_checked" {
		t.Fatal(item)
	}
	if _, err := os.Lstat(marker); !os.IsNotExist(err) {
		t.Fatal("launcher executed")
	}
}

func TestDetectDevinDesktopWithExcludedConfig(t *testing.T) {
	home := syntheticHome(t)
	t.Setenv("COLUMNS", "100")
	apps := filepath.Join(home, "apps")
	legacy := filepath.Join(home, ".windsurf")
	if err := os.Mkdir(legacy, 0700); err != nil {
		t.Fatal(err)
	}
	switch runtime.GOOS {
	case "darwin":
		writeFile(t, filepath.Join(apps, "Devin.app", "Contents", "Info.plist"), strings.ReplaceAll(sampleBundle, "OpenCode", "Devin"))
	case "linux":
		writeFile(t, filepath.Join(apps, "devin.desktop"), "[Desktop Entry]\nType=Application\nName=Devin\nExec=devin\n")
	case "windows":
		t.Setenv("APPDATA", legacy)
		writeFile(t, filepath.Join(apps, "Devin", "Devin.exe"), "MZfixture")
	default:
		t.Skip("no native desktop layout")
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(legacy, filepath.Join(home, ".config", "devin")); err != nil {
			t.Fatal(err)
		}
	}
	var out, stderr bytes.Buffer
	dirs := func(string) []string { return []string{apps} }
	if code := detectWithDesktop(nil, &out, &stderr, dirs); code != 0 {
		t.Fatal(code, stderr.String())
	}
	for line := range strings.Lines(out.String()) {
		if strings.Join(strings.Fields(line), " ") == "Devin Local Yes Check failed" {
			return
		}
	}
	t.Fatal(out.String())
}

func TestDesktopMetadataAmbiguity(t *testing.T) {
	for _, raw := range []string{"bplist00", strings.Replace(sampleBundle, "OpenCode", "Windsurf", 1), strings.Replace(sampleBundle, "Nested", "CFBundleIdentifier", 1), strings.Replace(sampleBundle, "1.0</string>", "</string>", 1)} {
		if _, err := bundleMetadata([]byte(raw)); err == nil {
			t.Fatal("accepted ambiguous bundle", raw)
		}
	}
	entry := "[Desktop Entry]\nType=Application\nName=Devin\nExec=devin\n"
	for _, raw := range []string{entry + "Hidden=true", entry + "Name=Devin", entry + entry, strings.Replace(entry, "Exec=devin", "Exec=windsurf", 1)} {
		if _, err := desktopEntry([]byte(raw)); err == nil {
			t.Fatal("accepted ambiguous desktop file", raw)
		}
	}
}
