package plan

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestCheckOverlap(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	target := filepath.Join(root, "target")
	for _, dir := range []string{source, target} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name     string
		paths    []string
		conflict bool
	}{
		{"independent", []string{target, filepath.Join(root, "other")}, false},
		{"same destination", []string{target, target}, true},
		{"nested destinations", []string{target, filepath.Join(target, "child")}, true},
		{"source nested", []string{filepath.Join(source, "child")}, true},
		{"source parent", []string{root}, true},
		{"prefix is not ancestor", []string{filepath.Join(root, "source-other")}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckOverlap(source, tc.paths)
			if (err != nil) != tc.conflict {
				t.Fatalf("error %v, conflict %v", err, tc.conflict)
			}
		})
	}
}

func TestCheckOverlapResolvesAliases(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "source")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(source, alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := CheckOverlap(source, []string{filepath.Join(alias, "missing")}); err == nil {
		t.Fatal("alias overlap accepted")
	}
	dangling := filepath.Join(root, "dangling")
	if err := os.Symlink(filepath.Join(root, "missing"), dangling); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolvePath(filepath.Join(dangling, "child")); err == nil {
		t.Fatal("dangling alias accepted")
	}
}

func TestCheckOverlapCaseAliases(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("case folding applies on macOS and Windows")
	}
	root := t.TempDir()
	if err := CheckOverlap(filepath.Join(root, "Source"), []string{filepath.Join(root, "source", "child")}); err == nil {
		t.Fatal("case alias accepted")
	}
}
