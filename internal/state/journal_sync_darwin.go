//go:build darwin

package state

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// syncJournalFile fails closed if F_FULLFSYNC fails. A successful call does not
// establish durable transaction ordering or directory-entry persistence.
func syncJournalFile(file *os.File) error {
	if file == nil {
		return fmt.Errorf("journal file is required")
	}
	if _, err := unix.FcntlInt(file.Fd(), unix.F_FULLFSYNC, 0); err != nil {
		return fmt.Errorf("full-sync journal: %w", err)
	}
	return nil
}
