//go:build darwin || linux

package securefs

import (
	"os"
	"testing"
)

func TestCheckStateRootRejectsGroupWritableDirectory(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := CheckStateRoot(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0770); err != nil {
		t.Fatal(err)
	}
	if err := CheckStateRoot(root); err == nil {
		t.Fatal("group-writable state root accepted")
	}
}
