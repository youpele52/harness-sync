//go:build darwin

package securefs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// A descriptor clone avoids the replaced source name but creates a new inode.
// A crash before recording that inode cannot be reconciled by stage identity.
func TestDarwinDescriptorCloneIdentity(t *testing.T) {
	dir := t.TempDir()
	parent, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	stage := filepath.Join(dir, "stage")
	if err := os.WriteFile(stage, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	handle, err := os.Open(stage)
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	if err := os.Rename(stage, stage+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stage, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	clone := func(name string) error { return unix.Fclonefileat(int(handle.Fd()), int(parent.Fd()), name, 0) }
	if err := clone("new"); err != nil {
		if errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EPERM) {
			t.Skipf("descriptor cloning unavailable: %v", err)
		}
		t.Fatal(err)
	}
	if err := clone("stage"); !errors.Is(err, unix.EEXIST) {
		t.Fatalf("occupied leaf not rejected: %v", err)
	}
	for name, want := range map[string]string{"stage": "foreign", "new": "original"} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(data) != want {
			t.Fatalf("%s: %q, %v", name, data, err)
		}
	}
	staged, err := handle.Stat()
	if err != nil {
		t.Fatal(err)
	}
	published, err := os.Lstat(filepath.Join(dir, "new"))
	if err != nil {
		t.Fatal(err)
	}
	if os.SameFile(staged, published) {
		t.Fatal("unexpected identity preservation: reassess clone provenance")
	}
}
