//go:build darwin || linux || windows

package state

import (
	"fmt"
	"os"

	"harness-sync/internal/securefs"
)

// Revalidate checks that the pinned state root and lock file still match their
// selected paths. It does not prove that uncooperative processes honor locks.
func (lock *MutationLock) Revalidate(root *os.Root) error {
	if root == nil || lock == nil || lock.file == nil {
		return fmt.Errorf("mutation lock is required")
	}
	if err := securefs.CheckStateRoot(root); err != nil {
		return err
	}
	pinned, err := root.Stat(".")
	if err != nil {
		return err
	}
	currentRoot, err := os.Lstat(root.Name())
	if err != nil || !currentRoot.IsDir() || !os.SameFile(pinned, currentRoot) {
		return fmt.Errorf("state root path changed")
	}
	locked, err := lock.file.Stat()
	if err != nil {
		return err
	}
	currentLock, err := root.Lstat("mutation.lock")
	if err != nil || !currentLock.Mode().IsRegular() || !os.SameFile(locked, currentLock) {
		return fmt.Errorf("mutation lock does not match state root")
	}
	return nil
}
