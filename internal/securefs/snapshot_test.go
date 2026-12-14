//go:build darwin || linux || windows

package securefs

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

func TestSnapshotEntryReadsRealFileAndDirectory(t *testing.T) {
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "dir"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "dir", "file"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	dir, err := OpenSnapshotEntry(root, "dir", true)
	if err != nil {
		t.Fatal(err)
	}
	children, err := dir.File().ReadDir(-1)
	if err != nil || len(children) != 1 || children[0].Name() != "file" {
		t.Fatalf("children %+v: %v", children, err)
	}
	if err := dir.Finish(); err != nil {
		t.Fatal(err)
	}
	if err := dir.Close(); err != nil {
		t.Fatal(err)
	}
	file, err := OpenSnapshotEntry(root, "dir/file", false)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(file.File())
	if err != nil || string(data) != "fixture" {
		t.Fatalf("file %q: %v", data, err)
	}
	if err := file.Finish(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}
