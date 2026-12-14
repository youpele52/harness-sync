//go:build darwin || linux

package state

import (
	"encoding/json"
	"fmt"
	"os"
)

func journalLockIdentity(root *os.Root, lock *MutationLock) (os.FileInfo, error) {
	if err := lock.Revalidate(root); err != nil {
		return nil, err
	}
	return lock.file.Stat()
}

func initialJournalData(root *os.Root, lock *MutationLock, journal Journal) ([]byte, os.FileInfo, error) {
	locked, err := journalLockIdentity(root, lock)
	if err != nil {
		return nil, nil, err
	}
	if _, err := CheckJournalCapacity(journal); err != nil {
		return nil, nil, err
	}
	if journal.Version != 2 {
		return nil, nil, fmt.Errorf("only v2 journal intents may be newly published")
	}
	if journal.ManifestSHA256 != "" {
		return nil, nil, fmt.Errorf("initial journal cannot contain manifest evidence")
	}
	for _, op := range journal.Operations {
		if op.StageEvidenceRecorded || op.StagedIdentity != "" || op.CompletionRecorded {
			return nil, nil, fmt.Errorf("initial journal cannot contain completion evidence")
		}
	}
	data, err := json.Marshal(journal)
	if err != nil {
		return nil, nil, err
	}
	if len(data) > MaxJournalBaseBytes {
		return nil, nil, fmt.Errorf("journal exceeds state read limit")
	}
	if _, err := ParseJournal(data); err != nil {
		return nil, nil, err
	}
	return data, locked, nil
}

func verifyInitialJournal(root *os.Root, lock *MutationLock, file *os.File, locked os.FileInfo, data []byte) error {
	opened, err := file.Stat()
	if err != nil {
		return err
	}
	named, err := root.Lstat("pending.json")
	if err != nil || !named.Mode().IsRegular() || !os.SameFile(opened, named) {
		return fmt.Errorf("journal identity changed; inspection required")
	}
	read, err := ReadJournal(root)
	if err != nil || read == nil {
		return fmt.Errorf("journal could not be verified after sync")
	}
	observed, err := json.Marshal(read)
	if err != nil || string(observed) != string(data) {
		return fmt.Errorf("journal changed after sync; inspection required")
	}
	final, err := root.Lstat("pending.json")
	if err != nil || !final.Mode().IsRegular() || !os.SameFile(opened, final) {
		return fmt.Errorf("journal identity changed after verification; inspection required")
	}
	finalLock, err := root.Lstat("mutation.lock")
	if err != nil || !finalLock.Mode().IsRegular() || !os.SameFile(locked, finalLock) {
		return fmt.Errorf("mutation lock changed; journal inspection required")
	}
	if err := lock.Revalidate(root); err != nil {
		return fmt.Errorf("state root or lock changed; journal inspection required: %w", err)
	}
	return nil
}
