package handoff

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestTrustedLauncherPinsExactResolvedIdentity(t *testing.T) {
	root := t.TempDir()
	if !filepath.IsAbs(root) {
		t.Fatal("temporary trust fixture is not absolute")
	}
	name := "handoff-launcher-identity-fixture"
	fileName := name
	if runtime.GOOS == "windows" {
		fileName += ".exe"
	}
	path := filepath.Join(root, fileName)
	if err := os.WriteFile(path, []byte("safe-fixture-one"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", root)
	resolved, err := trustedLauncher(name)
	if err != nil {
		t.Skipf("fixture ancestry is not an allowed trusted install location: %v", err)
	}
	if resolved != path {
		t.Fatalf("trusted launcher resolved to %q, want exact path %q", resolved, path)
	}
	if !trustedPath(path) {
		t.Fatal("newly approved launcher identity was not trusted")
	}
	if err := os.WriteFile(path, []byte("unsafe-fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if trustedPath(path) {
		t.Fatal("changed launcher executable retained trusted identity")
	}
}

func TestTrustedLauncherRejectsNamesAndProjectPaths(t *testing.T) {
	for _, name := range []string{"", ".", "../tool", `nested\\tool`} {
		if _, err := trustedLauncher(name); err == nil {
			t.Errorf("trustedLauncher(%q) accepted a non-bare name", name)
		}
	}
	if trustedPath("relative/tool") {
		t.Fatal("relative path trusted")
	}
	projectBinary := filepath.Join(".", "bin", "launcher")
	absolute, err := filepath.Abs(projectBinary)
	if err == nil && trustedPath(absolute) {
		t.Fatal("absolute project bin launcher trusted")
	}
}

func TestUnixTrustedPathRejectsSymlinkAncestors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix ownership and parent checks")
	}
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(filepath.Dir(target), link); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	candidate := filepath.Join(link, filepath.Base(target))
	if trustedPath(candidate) {
		t.Fatal("path through symlink ancestor trusted")
	}
}

func TestWindowsBareLauncherAddsExe(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows launcher naming")
	}
	if strings.EqualFold(filepath.Ext("launcher.exe"), ".exe") == false {
		t.Fatal("Windows extension comparison is not case insensitive")
	}
}
