//go:build darwin || linux

package securefs

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// CheckStateRoot rejects a state directory that is not owned by the current
// effective user or has group/other write mode bits. This mode-only check does
// not validate ACLs and cannot establish full state-root trust or provenance.
// Ancestry, ACLs, locks, manifest and journal must be validated separately.
func CheckStateRoot(root *os.Root) error {
	if root == nil {
		return fmt.Errorf("state root is required")
	}
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	var info unix.Stat_t
	if err := unix.Fstat(int(dir.Fd()), &info); err != nil {
		return err
	}
	if info.Mode&unix.S_IFMT != unix.S_IFDIR || info.Uid != uint32(os.Geteuid()) || info.Mode&0022 != 0 {
		return fmt.Errorf("state root must be owned by the effective user and not group/other writable")
	}
	return nil
}
