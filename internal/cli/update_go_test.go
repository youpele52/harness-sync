package cli

import (
	"context"
	"crypto/sha256"
	"debug/buildinfo"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func TestGoUpdateUsesTemporaryGOBINAndChecksWithoutChangingBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the updater's exclusive replacement is verified on native Unix")
	}
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	gopath, err := exec.Command("go", "env", "GOPATH").Output()
	if err != nil {
		t.Fatal(err)
	}
	gocache, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", filepath.Join(tmp, "home"))
	t.Setenv("GOPATH", strings.TrimSpace(string(gopath)))
	t.Setenv("GOCACHE", strings.TrimSpace(string(gocache)))
	bin := filepath.Join(tmp, "bin")
	if err := os.Mkdir(bin, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOBIN", bin)
	cmd := exec.Command("go", "install", "-mod=readonly", "./cmd/hs")
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install fixture to temporary GOBIN: %v\n%s", err, output)
	}
	exe := filepath.Join(bin, "hs")
	before, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := sha256.Sum256(before)
	detail, err := goUpdate(context.Background(), exe, "", true)
	if err != nil || !strings.Contains(detail, "no files changed") {
		t.Fatalf("check: detail=%q error=%v", detail, err)
	}
	after, err := os.ReadFile(exe)
	if err != nil || sha256.Sum256(after) != fingerprint {
		t.Fatalf("check changed installed executable: %v", err)
	}

	detail, err = goUpdate(context.Background(), exe, root, false)
	if err != nil || !strings.Contains(detail, "Updated hs") {
		t.Fatalf("update: detail=%q error=%v", detail, err)
	}
	if _, err := os.Stat(exe); err != nil {
		t.Fatalf("updated executable missing: %v", err)
	}
	if matches, _ := filepath.Glob(filepath.Join(bin, ".hs.backup-*")); len(matches) != 0 {
		t.Fatalf("successful update left backup(s): %v", matches)
	}
}

func TestGoUpdateRejectsNonGoProgramWithoutRunningIt(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	t.Setenv("GOBIN", bin)
	path := filepath.Join(bin, "hs")
	if err := os.WriteFile(path, []byte("not a Go executable"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := goUpdate(context.Background(), path, root, false); err == nil {
		t.Fatal("expected build information validation to reject the file")
	}
}

func TestIsReleaseGoBuild(t *testing.T) {
	for _, test := range []struct {
		name     string
		settings []debug.BuildSetting
		version  string
		release  bool
	}{
		{name: "pseudo version development build", version: "v0.0.0-20261215014809-abc123+dirty"},
		{name: "local install at a release tag", version: "v0.1.1", settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abc123"}}},
		{name: "packaged release at a tag", version: "v0.1.1", settings: []debug.BuildSetting{{Key: "vcs.revision", Value: "abc123"}, {Key: "-trimpath", Value: "true"}}, release: true},
		{name: "official version", version: "v1.2.3", release: true},
		{name: "vcs tag", settings: []debug.BuildSetting{{Key: "vcs.tag", Value: "v1.2.3-beta"}}, release: true},
		{name: "trimpath release", settings: []debug.BuildSetting{{Key: "-trimpath", Value: "true"}}, release: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := isReleaseGoBuild(&buildinfo.BuildInfo{Main: debug.Module{Version: test.version}, Settings: test.settings}); got != test.release {
				t.Fatalf("release=%v, want %v", got, test.release)
			}
		})
	}
}

func TestGoUpdateMacSystemAliasOnly(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("macOS system aliases")
	}
	if !samePath("/var/folders/fixture/hs", "/private/var/folders/fixture/hs") {
		t.Fatal("macOS temporary root alias rejected")
	}
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	link := filepath.Join(dir, "hs")
	if err := os.WriteFile(real, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	if _, err := inspectGoInstall(link); err == nil || !strings.Contains(err.Error(), "symlinked") {
		t.Fatal("accepted an arbitrary link", err)
	}
}
