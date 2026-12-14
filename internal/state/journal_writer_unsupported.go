//go:build !linux

package state

import (
	"fmt"
	"os"
)

func persistAtomicJournal(_ *os.Root, _ *MutationLock, _ Journal) error {
	return fmt.Errorf("atomic journal writing is unavailable on this platform")
}
