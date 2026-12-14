//go:build darwin || linux || windows

package securefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestObserveBoundedRejectsOversizedFiles(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "file"), []byte("12345"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	parent, err := OpenParentNoFollow(root, "file")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	if _, err := parent.ObserveBounded(4); err == nil {
		t.Fatal("oversized observation accepted")
	}
	if _, err := parent.ObserveBounded(0); err == nil {
		t.Fatal("unbounded limit accepted")
	}
	observed, err := parent.ObserveBounded(5)
	if err != nil || observed.Kind != "file" || observed.ContentSHA256 == "" {
		t.Fatalf("bounded observation %+v: %v", observed, err)
	}
}
