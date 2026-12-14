//go:build !darwin && !linux && !windows

package state

import (
	"fmt"
	"os"
)

func verifyAtomicJournal(_ *os.Root, _ *MutationLock, _ Journal) error {
	return fmt.Errorf("atomic journal verification is unavailable on this platform")
}
