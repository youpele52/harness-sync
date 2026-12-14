//go:build windows

package securefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsPinnedParentRejectsReparseAndReplacement(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "safe", "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	parent, err := OpenParentNoFollow(root, "safe/nested/file")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	if err := os.Rename(filepath.Join(dir, "safe", "nested"), filepath.Join(dir, "safe", "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "safe", "nested"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := parent.Revalidate(); err == nil {
		t.Fatal("replacement parent accepted")
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(filepath.Join(dir, "safe"), alias); err == nil {
		if other, err := OpenParentNoFollow(root, "alias/nested/file"); err == nil {
			other.Close()
			t.Fatal("reparse parent accepted")
		}
	} else {
		t.Logf("symlink privilege unavailable; restricted setup only: %v", err)
	}
}

func TestWindowsPinnedParentRejectsReservedPaths(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, name := range []string{"../outside", "C:/absolute", "NUL", "folder/file:stream", `folder\file`} {
		if parent, err := OpenParentNoFollow(root, name); err == nil {
			parent.Close()
			t.Fatalf("accepted %q", name)
		}
	}
}
