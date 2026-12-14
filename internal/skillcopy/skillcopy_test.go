package skillcopy

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDigestIgnoresPermissionsAndSortsTree(t *testing.T) {
	base := t.TempDir()
	first := filepath.Join(base, "first")
	second := filepath.Join(base, "second")
	for _, root := range []string{first, second} {
		if err := os.MkdirAll(filepath.Join(root, "nested"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, item := range []struct{ root, name, data string }{
		{first, "z.txt", "z"}, {first, "nested/a.txt", "a"},
		{second, "nested/a.txt", "a"}, {second, "z.txt", "z"},
	} {
		if err := os.WriteFile(filepath.Join(item.root, item.name), []byte(item.data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before, err := Digest(first)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(first, "z.txt"), 0700); err != nil {
		t.Fatal(err)
	}
	after, err := Digest(first)
	if err != nil || before != after {
		t.Fatalf("permission changed digest %q to %q: %v", before, after, err)
	}
	other, err := Digest(second)
	if err != nil || before != other {
		t.Fatalf("order changed digest %q to %q: %v", before, other, err)
	}
}

func TestDigestRejectsLinksAndSpecialEntries(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "tree")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "outside"), filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := Digest(root); err == nil {
		t.Fatal("accepted symlink")
	}
}

func TestStagePreservesTreeAndRemoveRequiresExactDigest(t *testing.T) {
	base := t.TempDir()
	source := filepath.Join(base, "source")
	destination := filepath.Join(base, "stage")
	if err := os.MkdirAll(filepath.Join(source, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("definition"), 0600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(source, "bin", "run")
	if err := os.WriteFile(executable, []byte("run"), 0700); err != nil {
		t.Fatal(err)
	}
	want, err := Digest(source)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Stage(source, destination)
	if err != nil || got != want {
		t.Fatalf("stage digest %q want %q: %v", got, want, err)
	}
	copied, err := Digest(destination)
	if err != nil || copied != want {
		t.Fatalf("copy digest %q want %q: %v", copied, want, err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(destination, "bin", "run"))
		if err != nil || info.Mode().Perm()&0111 != 0100 {
			t.Fatalf("executable bits not preserved: %v %v", info, err)
		}
	}
	if err := Remove(destination, strings.Repeat("0", 64)); err == nil {
		t.Fatal("removed tree with wrong digest")
	}
	if _, err := os.Stat(destination); err != nil {
		t.Fatalf("wrong digest removed tree: %v", err)
	}
	if err := Remove(destination, want); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(destination); !os.IsNotExist(err) {
		t.Fatalf("verified stage remains: %v", err)
	}
}

func TestStageRejectsExistingDestinationAndOverlap(t *testing.T) {
	base := t.TempDir()
	source := filepath.Join(base, "source")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Stage(source, source); err == nil {
		t.Fatal("accepted overlapping destination")
	}
	if err := os.Mkdir(filepath.Join(base, "existing"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Stage(source, filepath.Join(base, "existing")); err == nil {
		t.Fatal("accepted existing destination")
	}
}
