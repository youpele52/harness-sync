//go:build darwin || linux || windows

package state

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestMutationLockSerializesCooperatingInvocations(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	first, err := LockMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := LockMutations(root); err == nil {
		second.Close()
		first.Close()
		t.Fatal("concurrent mutation lock acquired")
	}
	if err := first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := LockMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := second.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestMutationLockConflictsAcrossProcesses(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := LockMutations(root)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	t.Setenv("HARNESS_SYNC_LOCK_FIXTURE", dir)
	child := exec.Command(os.Args[0], "-test.run=^TestMutationLockChild$")
	if output, err := child.CombinedOutput(); err != nil {
		t.Fatalf("child: %v: %s", err, output)
	}
}

func TestMutationLockChild(t *testing.T) {
	dir := os.Getenv("HARNESS_SYNC_LOCK_FIXTURE")
	if dir == "" {
		t.Skip("subprocess fixture only")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	lock, err := LockMutations(root)
	if err == nil {
		lock.Close()
		t.Fatal("child acquired held lock")
	}
}

func TestMutationLockRejectsForeignSymlink(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "foreign")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "mutation.lock")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := LockMutations(root); err == nil {
		t.Fatal("foreign symlink accepted")
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "keep" {
		t.Fatalf("foreign file changed: %v", err)
	}
}
