package state

import (
	"encoding/json"
	"fmt"
)

// ValidateJournalAdvance validates one monotonic durable-evidence transition.
// It does not persist data, verify filesystem provenance, or authorize writes.
func ValidateJournalAdvance(before, after Journal) error {
	for _, journal := range []Journal{before, after} {
		data, err := json.Marshal(journal)
		if err != nil {
			return err
		}
		if _, err := ParseJournal(data); err != nil {
			return err
		}
	}
	if before.Version != after.Version || before.Transaction != after.Transaction || before.PlanID != after.PlanID || before.ManifestGeneration != after.ManifestGeneration || len(before.Operations) != len(after.Operations) {
		return fmt.Errorf("journal intent changed")
	}
	if before.ManifestSHA256 != "" && before.ManifestSHA256 != after.ManifestSHA256 {
		return fmt.Errorf("manifest evidence changed or was removed")
	}
	changed := 0
	if before.ManifestSHA256 != after.ManifestSHA256 {
		changed++
	}
	for i, old := range before.Operations {
		next := after.Operations[i]
		if old.ID != next.ID || old.Destination != next.Destination || old.Action != next.Action || old.Kind != next.Kind || old.Precondition != next.Precondition || old.Desired != next.Desired || old.StageName != next.StageName {
			return fmt.Errorf("journal operation intent changed")
		}
		if old.StageEvidenceRecorded && (!next.StageEvidenceRecorded || old.StagedIdentity != next.StagedIdentity) {
			return fmt.Errorf("staged evidence changed or was removed")
		}
		if old.CompletionRecorded && !next.CompletionRecorded {
			return fmt.Errorf("completion evidence was removed")
		}
		if old.StageEvidenceRecorded != next.StageEvidenceRecorded {
			if old.CompletionRecorded != next.CompletionRecorded {
				return fmt.Errorf("staging and completion require separate durable transitions")
			}
			changed++
		} else if old.StagedIdentity != next.StagedIdentity {
			return fmt.Errorf("staged identity changed")
		}
		if old.CompletionRecorded != next.CompletionRecorded {
			changed++
		}
	}
	if changed != 1 {
		return fmt.Errorf("journal must advance exactly one evidence item")
	}
	return nil
}
