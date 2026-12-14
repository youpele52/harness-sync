package securefs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRootIdentityDetectsReplacement(t *testing.T) {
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
	first, err := RootIdentity(root)
	if err != nil || first == "" {
		t.Fatalf("identity %q: %v", first, err)
	}
	again, err := RootIdentity(root)
	if err != nil || first != again {
		t.Fatalf("identity changed %q %q: %v", first, again, err)
	}
	if err := os.Rename(dir, filepath.Join(base, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := RootIdentity(root); err == nil {
		t.Fatal("replacement root accepted")
	}
}
