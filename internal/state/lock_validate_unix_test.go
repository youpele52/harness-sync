//go:build darwin || linux

package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMutationLockRevalidateRejectsMovedRoot(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "state")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := LockMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := lock.Revalidate(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, filepath.Join(base, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := lock.Revalidate(root); err == nil {
		t.Fatal("moved state root accepted")
	}
}

func TestMutationLockRevalidateRejectsReplacedLock(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := LockMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := os.Rename(filepath.Join(base, "mutation.lock"), filepath.Join(base, "old-lock")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "mutation.lock"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := lock.Revalidate(root); err == nil {
		t.Fatal("replacement lock accepted")
	}
}
