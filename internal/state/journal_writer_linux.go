//go:build linux

package state

import "os"

func persistAtomicJournal(root *os.Root, lock *MutationLock, journal Journal) error {
	if _, err := journalLockIdentity(root, lock); err != nil {
		return err
	}
	current, err := ReadJournal(root)
	if err != nil {
		return err
	}
	if current == nil {
		return createAtomicInitialJournalLinux(root, lock, journal)
	}
	return appendAtomicJournalDeltaLinux(root, lock, journal)
}
