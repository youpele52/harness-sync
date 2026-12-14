package plan

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// EvaluateRecovery derives a conservative decision from validated records and
// independently collected observations. journalDurable must only be true when
// the caller has verified durable journal publication. manifestAliasesVerified
// must only be true after destination aliases have been checked under lock. This
// function does not lock, write, adopt, delete, or verify durability itself.
// A decision covers only this operation; every operation and the complete
// reviewed filtered selection must be checked before finalizing a transaction.
func EvaluateRecovery(journal state.Journal, operation state.JournalOperation, destination securefs.Observation, stage *securefs.Observation, manifest *state.Manifest, journalDurable, manifestAliasesVerified bool) (RecoveryDecision, error) {
	data, err := json.Marshal(journal)
	if err != nil {
		return RecoveryConflict, err
	}
	validated, err := state.ParseJournal(data)
	if err != nil {
		return RecoveryConflict, err
	}
	found := false
	for _, item := range validated.Operations {
		if item == operation {
			found = true
			break
		}
	}
	if !found {
		return RecoveryConflict, fmt.Errorf("operation is not in the validated journal")
	}
	if !journalDurable {
		return RecoveryConflict, nil
	}
	committed := false
	manifestDigest := ""
	var record *state.OwnedEntry
	if manifest != nil {
		data, err := json.Marshal(manifest)
		if err != nil {
			return RecoveryConflict, err
		}
		parsed, err := state.ParseManifest(data)
		if err != nil {
			return RecoveryConflict, err
		}
		sum := sha256.Sum256(data)
		manifestDigest = fmt.Sprintf("%x", sum)
		if parsed.LastTransaction == journal.Transaction {
			if parsed.Generation == journal.ManifestGeneration {
				return RecoveryConflict, nil
			}
			committed = true
		} else if parsed.Generation != journal.ManifestGeneration {
			return RecoveryConflict, nil
		}
		for i := range parsed.Entries {
			if targetPathKey(parsed.Entries[i].Destination) == targetPathKey(operation.Destination) {
				if parsed.Entries[i].Destination != operation.Destination {
					return RecoveryConflict, nil
				}
				record = &parsed.Entries[i]
				break
			}
		}
	} else if journal.ManifestGeneration != "absent" {
		return RecoveryConflict, nil
	}
	resultMatches := matchesJournalResult(operation, destination)
	if committed && operation.Kind == "directory" && destination.Kind == "directory" && destination.DirectoryOwnedContentsVerified && destination.DirectoryPlanID == journal.PlanID && destination.DirectoryManifestSHA256 != "" && destination.DirectoryManifestSHA256 == manifestDigest {
		resultMatches = true
	}
	if committed {
		if !manifestAliasesVerified {
			return RecoveryConflict, nil
		}
		if operation.Action == "delete" {
			return DecideRecovery(RecoveryEvidence{Operation: "delete", ManifestCommitted: true, ResultMatches: resultMatches && record == nil}), nil
		}
		if record == nil || !state.MatchesOwned(record, observedOwned(operation, destination)) {
			return RecoveryConflict, nil
		}
		return DecideRecovery(RecoveryEvidence{Operation: operation.Action, ManifestCommitted: true, ResultMatches: resultMatches, InstalledIdentityKnown: true, InstalledIdentityMatch: true}), nil
	}
	preStateMatches := matchesJournalPrecondition(operation.Destination, operation.Precondition, destination)
	if operation.Action == "delete" {
		return DecideRecovery(RecoveryEvidence{Operation: "delete", PreStateMatches: preStateMatches}), nil
	}
	if stage == nil {
		return RecoveryConflict, nil
	}
	if !operation.StageEvidenceRecorded && stage.Kind != "absent" {
		return RecoveryConflict, nil
	}
	stageMatches := operation.StageEvidenceRecorded && stage.Identity == operation.StagedIdentity && matchesJournalResult(operation, *stage)
	installedMatches := operation.StageEvidenceRecorded && destination.Identity != "" && destination.Identity == operation.StagedIdentity && resultMatches
	if operation.StageEvidenceRecorded && !stageMatches && !(stage.Kind == "absent" && installedMatches) {
		return RecoveryConflict, nil
	}
	return DecideRecovery(RecoveryEvidence{
		Operation: operation.Action, PreStateMatches: preStateMatches, CompletionDurable: operation.CompletionRecorded,
		StagedEvidenceDurable: operation.StageEvidenceRecorded, StagedObjectMatches: stageMatches,
		InstalledIdentityKnown: operation.StagedIdentity != "", InstalledIdentityMatch: destination.Identity != "" && destination.Identity == operation.StagedIdentity,
		ResultMatches: resultMatches,
	}), nil
}

func matchesJournalPrecondition(destination string, expected state.JournalPrecondition, actual securefs.Observation) bool {
	if expected.Kind == "absent" {
		return actual.Kind == "absent"
	}
	if expected.Identity == "" || expected.Identity != actual.Identity {
		return false
	}
	switch expected.Kind {
	case "file", "copy":
		return actual.Kind == "file" && expected.ContentSHA256 == actual.ContentSHA256
	case "link":
		return actual.Kind == "link" && expected.Target == absoluteObservedTarget(destination, actual.LinkTarget)
	case "directory":
		return actual.Kind == "directory" && actual.DirectoryEmpty != nil && *actual.DirectoryEmpty
	default:
		return false
	}
}

func matchesJournalResult(operation state.JournalOperation, actual securefs.Observation) bool {
	if operation.Action == "delete" {
		return actual.Kind == "absent"
	}
	switch operation.Kind {
	case "file", "copy":
		return actual.Kind == "file" && actual.ContentSHA256 == operation.Desired
	case "link":
		return actual.Kind == "link" && absoluteObservedTarget(operation.Destination, actual.LinkTarget) == operation.Desired
	case "directory":
		return actual.Kind == "directory" && actual.DirectoryEmpty != nil && *actual.DirectoryEmpty
	default:
		return false
	}
}

func observedOwned(operation state.JournalOperation, observed securefs.Observation) state.OwnedEntry {
	entry := state.OwnedEntry{Destination: operation.Destination, Kind: operation.Kind, Identity: observed.Identity}
	if operation.Kind == "link" {
		entry.Target = absoluteObservedTarget(operation.Destination, observed.LinkTarget)
	} else {
		entry.ContentSHA256 = observed.ContentSHA256
	}
	return entry
}

func absoluteObservedTarget(destination, target string) string {
	if target == "" {
		return ""
	}
	if filepath.IsAbs(target) {
		return filepath.Clean(target)
	}
	if destination == "" {
		return ""
	}
	return filepath.Clean(filepath.Join(filepath.Dir(destination), target))
}
