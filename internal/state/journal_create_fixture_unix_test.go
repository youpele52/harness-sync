//go:build darwin || linux

package state

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/sys/unix"
)

// createInitialJournal is a fixture-only non-atomic candidate. Interrupted
// creation is left for inspection and must block mutations. It does not satisfy
// the plan's atomic-publication requirement and must not be used in production.
func createInitialJournal(root *os.Root, lock *MutationLock, journal Journal) error {
	data, locked, err := initialJournalData(root, lock, journal)
	if err != nil {
		return err
	}
	directory, err := root.Open(".")
	if err != nil {
		return err
	}
	defer directory.Close()
	fd, err := unix.Openat(int(directory.Fd()), "pending.json", unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0600)
	if err != nil {
		return fmt.Errorf("create initial journal: %w", err)
	}
	file := os.NewFile(uintptr(fd), "pending.json")
	if file == nil {
		unix.Close(fd)
		return fmt.Errorf("journal remains for inspection: invalid descriptor")
	}
	defer file.Close()
	if n, err := file.Write(data); err != nil || n != len(data) {
		if err == nil {
			err = io.ErrShortWrite
		}
		return fmt.Errorf("journal remains for inspection: %w", err)
	}
	if err := syncJournalFile(file); err != nil {
		return fmt.Errorf("journal remains for inspection: %w", err)
	}
	if err := directory.Sync(); err != nil {
		return fmt.Errorf("journal remains for inspection: %w", err)
	}
	if err := verifyInitialJournal(root, lock, file, locked, data); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("journal close failed; inspection required: %w", err)
	}
	return nil
}
