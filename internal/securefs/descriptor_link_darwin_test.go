//go:build darwin

package securefs

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// This probes an isolated fixture only. A successful result would still need
// portability, crash-durability, and security review before production use.
func TestDarwinDescriptorLinkProbe(t *testing.T) {
	base := t.TempDir()
	original := filepath.Join(base, "stage")
	if err := os.WriteFile(original, []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(original)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := os.Rename(original, filepath.Join(base, "old-stage")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(original, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	path := fmt.Sprintf("/dev/fd/%d", file.Fd())
	if err := unix.Linkat(unix.AT_FDCWD, path, int(directory.Fd()), "published", unix.AT_SYMLINK_FOLLOW); err != nil {
		t.Skipf("descriptor link unavailable on this filesystem: %v", err)
	}
	published, err := os.Stat(filepath.Join(base, "published"))
	if err != nil {
		t.Fatal(err)
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(opened, published) {
		t.Fatalf("descriptor link did not preserve staged identity: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(base, "published"))
	if err != nil || string(data) != "owned" {
		t.Fatalf("descriptor link content %q: %v", data, err)
	}
	t.Log("descriptor link preserved the opened inode in this isolated fixture; this is not production validation")
}
