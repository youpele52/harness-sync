//go:build darwin || linux

package securefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPinnedParentRejectsSymlinkAndChangedDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "safe", "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("safe", filepath.Join(dir, "alias")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if parent, err := OpenParentNoFollow(root, "alias/nested/file"); err == nil {
		parent.Close()
		t.Fatal("symlink parent accepted")
	}
	parent, err := OpenParentNoFollow(root, "safe/nested/file")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	if parent.leaf != "file" || parent.Revalidate() != nil {
		t.Fatal("valid pinned parent rejected")
	}
	if err := os.Rename(filepath.Join(dir, "safe", "nested"), filepath.Join(dir, "safe", "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "safe", "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := parent.Revalidate(); err == nil {
		t.Fatal("replacement parent accepted")
	}
}

func TestPinnedParentDetectsRootReplacement(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "root")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	parent, err := OpenParentNoFollow(root, "file")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	if err := os.Rename(dir, filepath.Join(base, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := parent.Revalidate(); err == nil {
		t.Fatal("replacement root accepted")
	}
}

func TestPinnedParentRejectsUnsafeRelativeNames(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, name := range []string{"", ".", "../outside", "/absolute", "a//b", `a\b`} {
		if parent, err := OpenParentNoFollow(root, name); err == nil {
			parent.Close()
			t.Fatalf("accepted %q", name)
		}
	}
}
