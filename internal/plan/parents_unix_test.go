//go:build darwin || linux

package plan

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestMissingParentsDoesNotFollowSymlinks(t *testing.T) {
	base := t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "real"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real", filepath.Join(base, "alias")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := MissingParents(root, "alias/child/file"); err == nil {
		t.Fatal("symlink parent accepted")
	}
	got, err := MissingParents(root, "real/missing/child/file")
	want := []string{filepath.Join(base, "real", "missing"), filepath.Join(base, "real", "missing", "child")}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("parents %v: %v", got, err)
	}
	if _, err := os.Lstat(want[0]); !os.IsNotExist(err) {
		t.Fatalf("directory created: %v", err)
	}
}
