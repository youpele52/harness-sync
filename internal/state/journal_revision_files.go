package state

import (
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"
)

const journalRevisionPrefix = "pending-rev-"
const maxLegacyRevisions = 10000

func journalRevisionName(sequence uint64) string {
	return fmt.Sprintf("%s%016x.json", journalRevisionPrefix, sequence)
}

// Read both formats in one pass so they cannot be independently classified
// from two different directory listings. Recheck after reading the payloads.
func journalHistoryNames(root *os.Root) (revisions, deltas []string, err error) {
	directory, err := root.Open(".")
	if err != nil {
		return nil, nil, err
	}
	defer directory.Close()
	for remaining := 20000; ; {
		entries, err := directory.ReadDir(min(512, remaining+1))
		if err != nil && err != io.EOF {
			return nil, nil, err
		}
		remaining -= len(entries)
		if remaining < 0 {
			return nil, nil, fmt.Errorf("state directory exceeds journal inspection limit")
		}
		for _, entry := range entries {
			name := entry.Name()
			key := name
			if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
				key = strings.ToLower(key)
			}
			switch {
			case strings.HasPrefix(key, journalRevisionPrefix):
				revisions = append(revisions, name)
			case strings.HasPrefix(key, journalDeltaPrefix):
				deltas = append(deltas, name)
			}
		}
		if err == io.EOF {
			break
		}
		if len(entries) == 0 {
			return nil, nil, io.ErrNoProgress
		}
	}
	if len(revisions) != 0 && len(deltas) != 0 {
		return nil, nil, fmt.Errorf("mixed legacy journal revisions and delta history require inspection")
	}
	if len(revisions) > maxLegacyRevisions || len(deltas) > MaxJournalDeltas {
		return nil, nil, fmt.Errorf("journal history exceeds inspection limits")
	}
	names, expected := deltas, journalDeltaName
	if len(revisions) > 0 {
		names, expected = revisions, journalRevisionName
	}
	slices.Sort(names)
	for i, name := range names {
		if name != expected(uint64(i+1)) {
			return nil, nil, fmt.Errorf("journal history sequence is ambiguous or incomplete")
		}
	}
	return revisions, deltas, nil
}
