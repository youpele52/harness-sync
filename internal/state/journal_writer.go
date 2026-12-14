package state

import (
	"fmt"
	"os"
)

// AtomicJournalWriter is a gated candidate, not authorization for a transaction.
// There is no successful production constructor until native validation and
// the complete manifest/recovery lifecycle are available.
type AtomicJournalWriter struct {
	root *os.Root
	lock *MutationLock
}

// OpenAtomicJournalWriter deliberately remains disabled. Cross-compilation and
// fixture tests do not establish the native release gate.
func OpenAtomicJournalWriter(_ *os.Root, _ *MutationLock) (*AtomicJournalWriter, error) {
	return nil, fmt.Errorf("atomic journal writer is gated pending native validation and recovery integration")
}

// Persist creates initial intent or advances one immutable revision. The
// writer cannot be obtained through production code while the gate is closed.
// Verify checks the exact current journal and mutation lock without writing.
func (writer *AtomicJournalWriter) Verify(journal Journal) error {
	if writer == nil || writer.root == nil || writer.lock == nil {
		return fmt.Errorf("atomic journal writer is unavailable")
	}
	return verifyAtomicJournal(writer.root, writer.lock, journal)
}

func (writer *AtomicJournalWriter) Persist(journal Journal) error {
	if writer == nil || writer.root == nil || writer.lock == nil {
		return fmt.Errorf("atomic journal writer is unavailable")
	}
	return persistAtomicJournal(writer.root, writer.lock, journal)
}
