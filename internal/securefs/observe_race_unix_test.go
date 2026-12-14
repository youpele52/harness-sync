//go:build darwin || linux

package securefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestObserveRejectsSameContentForeignReplacement(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, []byte("same"), 0600); err != nil {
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
	var replacementErr error
	_, err = parent.observe(func() {
		if replacementErr = os.Rename(file, filepath.Join(dir, "old")); replacementErr != nil {
			return
		}
		replacementErr = os.WriteFile(file, []byte("same"), 0600)
	})
	if replacementErr != nil {
		t.Fatal(replacementErr)
	}
	if err == nil {
		t.Fatal("same-content foreign replacement accepted")
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "same" {
		t.Fatalf("foreign replacement changed: %v", err)
	}
}
