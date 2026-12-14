//go:build darwin

package securefs

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// This probes syscall availability in a temporary fixture only. It does not
// establish power-loss guarantees, supported filesystems, or an ordering for
// a complete transaction.
func TestDarwinFullSyncFixtureProbe(t *testing.T) {
	base := t.TempDir()
	file, err := os.OpenFile(filepath.Join(base, "stage"), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.Write([]byte("fixture")); err != nil {
		t.Fatal(err)
	}
	if _, err := unix.FcntlInt(file.Fd(), unix.F_FULLFSYNC, 0); err != nil {
		t.Skipf("F_FULLFSYNC unavailable in this fixture: %v", err)
	}
	directory, err := os.Open(base)
	if err != nil {
		t.Fatal(err)
	}
	defer directory.Close()
	if err := directory.Sync(); err != nil {
		t.Skipf("directory sync unavailable in this fixture: %v", err)
	}
}
