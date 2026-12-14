//go:build windows

package securefs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsPrivateStateCreation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private state")
	if err := MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	if err := MkdirPrivate(dir); !errors.Is(err, os.ErrExist) {
		t.Fatalf("recreated directory: %v", err)
	}
	root, err := OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := CheckStateRoot(root); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "manifest.json")
	f, err := CreatePrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.WriteString("original"); err != nil {
		f.Close()
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if other, err := CreatePrivate(path); !errors.Is(err, os.ErrExist) {
		if other != nil {
			other.Close()
		}
		t.Fatalf("recreated file: %v", err)
	}
	parent, err := OpenParentNoFollow(root, "manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	data, err := parent.ReadPrivateRegular(128)
	if err != nil || string(data) != "original" {
		t.Fatalf("private read: %q, %v", data, err)
	}
}
