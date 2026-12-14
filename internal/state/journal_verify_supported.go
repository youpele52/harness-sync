//go:build darwin || linux || windows

package state

import (
	"fmt"
	"os"
	"reflect"
)

// verifyAtomicJournal verifies the current history while the matching lock is
// held. It does not establish that the journal was durably published.
func verifyAtomicJournal(root *os.Root, lock *MutationLock, expected Journal) error {
	if err := lock.Revalidate(root); err != nil {
		return err
	}
	current, err := ReadJournal(root)
	if err != nil {
		return err
	}
	if current == nil || !reflect.DeepEqual(*current, expected) {
		return fmt.Errorf("journal is missing or changed")
	}
	return lock.Revalidate(root)
}
