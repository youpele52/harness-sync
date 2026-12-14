//go:build darwin || linux

package securefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadPrivateRegularRejectsGroupWritableFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "state.json")
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	parent, err := OpenParentNoFollow(root, "state.json")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	if _, err := parent.ReadPrivateRegular(100); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0660); err != nil {
		t.Fatal(err)
	}
	if _, err := parent.ReadPrivateRegular(100); err == nil {
		t.Fatal("group-writable state file accepted")
	}
}

func TestReadRegularRejectsLeafLinksAndOversize(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("content"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("file", filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	file, err := OpenParentNoFollow(root, "file")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data, err := file.ReadRegular(7)
	if err != nil || string(data) != "content" {
		t.Fatalf("data %q: %v", data, err)
	}
	if _, err := file.ReadRegular(6); err == nil {
		t.Fatal("oversized input accepted")
	}
	link, err := OpenParentNoFollow(root, "link")
	if err != nil {
		t.Fatal(err)
	}
	defer link.Close()
	if _, err := link.ReadRegular(0); err == nil {
		t.Fatal("symlink read as authored file")
	}
}
