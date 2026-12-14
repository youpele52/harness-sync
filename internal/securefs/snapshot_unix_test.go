//go:build darwin || linux

package securefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotEntryRejectsSymlinkAndReplacement(t *testing.T) {
	rootPath := t.TempDir()
	original := filepath.Join(rootPath, "file")
	if err := os.WriteFile(original, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(original, filepath.Join(rootPath, "alias")); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	entry, err := OpenSnapshotEntry(root, "file", false)
	if err != nil {
		t.Fatal(err)
	}
	defer entry.Close()
	if err := os.Rename(original, filepath.Join(rootPath, "old")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("alias", original); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := entry.Finish(); err == nil {
		t.Fatal("symlink replacement to same inode accepted")
	}
	if next, err := OpenSnapshotEntry(root, "file", false); err == nil {
		next.Close()
		t.Fatal("symlink source accepted")
	}
}

func TestSnapshotDirectoryDetectsChangedChildren(t *testing.T) {
	rootPath := t.TempDir()
	if err := os.Mkdir(filepath.Join(rootPath, "dir"), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	entry, err := OpenSnapshotEntry(root, "dir", true)
	if err != nil {
		t.Fatal(err)
	}
	defer entry.Close()
	if err := os.WriteFile(filepath.Join(rootPath, "dir", "new"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := entry.Finish(); err == nil {
		t.Fatal("changed directory accepted")
	}
}

func TestSnapshotEntryRejectsSymlinkedParent(t *testing.T) {
	rootPath := t.TempDir()
	if err := os.Mkdir(filepath.Join(rootPath, "real"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootPath, "real", "file"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(rootPath, "alias")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if entry, err := OpenSnapshotEntry(root, "alias/file", false); err == nil {
		entry.Close()
		t.Fatal("symlinked parent accepted")
	}
}
