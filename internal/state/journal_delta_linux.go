//go:build linux

package state

import (
	"fmt"
	"os"
	"reflect"
	"slices"

	"harness-sync/internal/securefs"
)

// appendAtomicJournalDeltaLinux publishes one bounded immutable transition.
// This candidate remains gated and cannot authorize production transactions.
func appendAtomicJournalDeltaLinux(root *os.Root, lock *MutationLock, next Journal) error {
	locked, err := journalLockIdentity(root, lock)
	if err != nil {
		return err
	}
	legacy, names, err := journalHistoryNames(root)
	if err != nil {
		return err
	}
	if len(legacy) != 0 {
		return fmt.Errorf("legacy full-record journal is read-only and requires inspection")
	}
	if len(names) >= MaxJournalDeltas {
		return fmt.Errorf("journal delta count exceeds limit")
	}
	current, err := ReadJournal(root)
	if err != nil {
		return err
	}
	if current == nil {
		return fmt.Errorf("initial journal is absent")
	}
	if current.Version != 2 {
		return fmt.Errorf("legacy v1 pending journal is read-only and requires inspection")
	}
	if err := ValidateJournalAdvance(*current, next); err != nil {
		return err
	}
	previousName := "pending.json"
	if len(names) > 0 {
		previousName = names[len(names)-1]
	}
	parent, err := securefs.OpenParentNoFollow(root, previousName)
	if err != nil {
		return err
	}
	limit := int64(MaxJournalBaseBytes)
	if len(names) > 0 {
		limit = MaxJournalDeltaBytes
	}
	previous, readErr := parent.ReadPrivateRegular(limit)
	closeErr := parent.Close()
	if readErr != nil {
		return readErr
	}
	if closeErr != nil {
		return closeErr
	}
	encoded, err := EncodeJournalDelta(uint64(len(names))+1, previous, *current, next)
	if err != nil {
		return err
	}
	currentAgain, err := ReadJournal(root)
	if err != nil || currentAgain == nil || !reflect.DeepEqual(*currentAgain, *current) {
		return fmt.Errorf("journal changed while preparing delta")
	}
	legacyAgain, namesAgain, err := journalHistoryNames(root)
	if err != nil || len(legacyAgain) > 0 || !slices.Equal(names, namesAgain) {
		return fmt.Errorf("journal delta set changed while preparing publication")
	}
	name := journalDeltaName(uint64(len(names)) + 1)
	file, err := publishAnonymousJournalFileLinux(root, lock, name, encoded)
	if err != nil {
		return err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return err
	}
	entry, err := root.Lstat(name)
	if err != nil || !entry.Mode().IsRegular() || !os.SameFile(opened, entry) {
		return fmt.Errorf("journal delta identity changed; inspection required")
	}
	verified, err := ReadJournal(root)
	if err != nil || verified == nil || !reflect.DeepEqual(*verified, next) {
		return fmt.Errorf("journal delta could not be verified; inspection required")
	}
	final, err := root.Lstat(name)
	if err != nil || !final.Mode().IsRegular() || !os.SameFile(opened, final) {
		return fmt.Errorf("journal delta changed after verification; inspection required")
	}
	finalLock, err := root.Lstat("mutation.lock")
	if err != nil || !finalLock.Mode().IsRegular() || !os.SameFile(locked, finalLock) {
		return fmt.Errorf("mutation lock changed; journal inspection required")
	}
	if err := lock.Revalidate(root); err != nil {
		return fmt.Errorf("state root or lock changed; journal inspection required: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("journal delta close failed; inspection required: %w", err)
	}
	return nil
}
