package state

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"harness-sync/internal/securefs"
)

// ReadJournal returns nil only when the pending journal itself is absent. It
// never clears a journal or decides recovery and must not be used as proof of
// durable publication without the corresponding transaction checks.
func ReadJournal(root *os.Root) (*Journal, error) {
	if err := securefs.CheckStateRoot(root); err != nil {
		return nil, err
	}
	revisions, deltas, err := journalHistoryNames(root)
	if err != nil {
		return nil, err
	}
	parent, err := securefs.OpenParentNoFollow(root, "pending.json")
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	data, err := parent.ReadPrivateRegular(MaxJournalBaseBytes)
	if errors.Is(err, os.ErrNotExist) {
		if len(revisions) != 0 || len(deltas) != 0 {
			return nil, fmt.Errorf("orphaned journal history requires inspection")
		}
		if err := verifyJournalHistoryNames(root, revisions, deltas); err != nil {
			return nil, err
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var journal *Journal
	if len(deltas) != 0 {
		journal, err = readDeltaHistory(root, data, deltas)
	} else if len(revisions) == 0 {
		parsed, parseErr := ParseJournal(data)
		if parseErr != nil {
			return nil, parseErr
		}
		if parsed.Version == 2 {
			parsed, parseErr = ReplayJournalDeltas(data, nil)
			if parseErr != nil {
				return nil, parseErr
			}
		}
		journal = &parsed
	} else {
		journal, err = readLegacyJournalHistory(root, data, revisions)
	}
	if err != nil {
		return nil, err
	}
	if err := verifyJournalHistoryNames(root, revisions, deltas); err != nil {
		return nil, err
	}
	return journal, nil
}

// Legacy full-record histories remain readable as pending conflicts but are
// never written or upgraded by the new journal writer.
func readLegacyJournalHistory(root *os.Root, initial []byte, names []string) (*Journal, error) {
	if len(initial) > MaxJournalBaseBytes {
		return nil, fmt.Errorf("legacy initial journal exceeds byte limit")
	}
	history, err := newJournalHistory(initial)
	if err != nil {
		return nil, err
	}
	total := int64(len(initial))
	for _, name := range names {
		entry, err := securefs.OpenParentNoFollow(root, name)
		if err != nil {
			return nil, err
		}
		revision, readErr := entry.ReadPrivateRegular(MaxJournalBaseBytes)
		closeErr := entry.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		total += int64(len(revision))
		if total > MaxJournalTotalBytes {
			return nil, fmt.Errorf("legacy journal history exceeds total byte limit")
		}
		if err := history.advance(revision); err != nil {
			return nil, fmt.Errorf("invalid legacy journal revision %s: %w", name, err)
		}
	}
	return &history.current, nil
}

func readDeltaHistory(root *os.Root, initial []byte, names []string) (*Journal, error) {
	if len(names) > MaxJournalDeltas {
		return nil, fmt.Errorf("journal delta count exceeds limit")
	}
	deltas := make([][]byte, 0, len(names))
	total := int64(len(initial))
	for _, name := range names {
		entry, err := securefs.OpenParentNoFollow(root, name)
		if err != nil {
			return nil, err
		}
		delta, readErr := entry.ReadPrivateRegular(MaxJournalDeltaBytes)
		closeErr := entry.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}
		total += int64(len(delta))
		if total > MaxJournalTotalBytes {
			return nil, fmt.Errorf("journal history exceeds total byte limit")
		}
		deltas = append(deltas, delta)
	}
	journal, err := ReplayJournalDeltas(initial, deltas)
	if err != nil {
		return nil, err
	}
	return &journal, nil
}

func verifyJournalHistoryNames(root *os.Root, revisions, deltas []string) error {
	currentRevisions, currentDeltas, err := journalHistoryNames(root)
	if err != nil || !slices.Equal(revisions, currentRevisions) || !slices.Equal(deltas, currentDeltas) {
		return fmt.Errorf("journal history changed during inspection")
	}
	return nil
}
