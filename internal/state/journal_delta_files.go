package state

import (
	"fmt"
	"strconv"
	"strings"
)

const journalDeltaPrefix = "pending-delta-"

func journalDeltaName(sequence uint64) string {
	return fmt.Sprintf("%s%016x.json", journalDeltaPrefix, sequence)
}

func validJournalDeltaName(name string) bool {
	if !strings.HasPrefix(name, journalDeltaPrefix) || !strings.HasSuffix(name, ".json") {
		return false
	}
	value := strings.TrimSuffix(strings.TrimPrefix(name, journalDeltaPrefix), ".json")
	if len(value) != 16 {
		return false
	}
	sequence, err := strconv.ParseUint(value, 16, 64)
	return err == nil && sequence > 0 && sequence <= MaxJournalDeltas && name == journalDeltaName(sequence)
}
