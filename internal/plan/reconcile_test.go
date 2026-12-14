package plan

import (
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func TestEvaluateRecoveryRequiresDurableProvenance(t *testing.T) {
	base := t.TempDir()
	destination := filepath.Join(base, "target")
	hash := strings.Repeat("a", 64)
	op := state.JournalOperation{ID: "create", Destination: destination, Action: "create", Kind: "file", Precondition: state.JournalPrecondition{Kind: "absent"}, Desired: hash, StageName: ".harness-sync-stage-" + strings.Repeat("b", 32)}
	journal := state.Journal{Version: 1, Transaction: "transaction", PlanID: strings.Repeat("c", 64), ManifestGeneration: "absent", Operations: []state.JournalOperation{op}}
	absent := securefs.Observation{Kind: "absent"}
	decision, err := EvaluateRecovery(journal, op, absent, &absent, nil, true, false)
	if err != nil || decision != RecoveryRetry {
		t.Fatalf("pre-write %s: %v", decision, err)
	}
	foreign := securefs.Observation{Kind: "file", Identity: "foreign", ContentSHA256: hash}
	decision, err = EvaluateRecovery(journal, op, foreign, &absent, nil, true, false)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("foreign %s: %v", decision, err)
	}
	op.StagedIdentity, op.StageEvidenceRecorded = "staged", true
	journal.Operations[0] = op
	stage := securefs.Observation{Kind: "file", Identity: "staged", ContentSHA256: hash}
	decision, err = EvaluateRecovery(journal, op, stage, &stage, nil, true, false)
	if err != nil || decision != RecoveryRecognize {
		t.Fatalf("durable stage %s: %v", decision, err)
	}
	foreignStage := stage
	foreignStage.Identity = "foreign"
	decision, err = EvaluateRecovery(journal, op, stage, &foreignStage, nil, true, false)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("foreign stage %s: %v", decision, err)
	}
	decision, err = EvaluateRecovery(journal, op, stage, &stage, nil, false, false)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("nondurable journal %s: %v", decision, err)
	}
}

func TestEvaluateRecoveryDoesNotInferUncommittedDeletion(t *testing.T) {
	base := t.TempDir()
	destination, target := filepath.Join(base, "target"), filepath.Join(base, "source")
	op := state.JournalOperation{ID: "delete", Destination: destination, Action: "delete", Kind: "link", Precondition: state.JournalPrecondition{Kind: "link", Identity: "owned", Target: target}}
	journal := state.Journal{Version: 1, Transaction: "transaction", PlanID: strings.Repeat("c", 64), ManifestGeneration: "old", Operations: []state.JournalOperation{op}}
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "old", LastTransaction: "previous", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: filepath.Join(base, "source-root"), Identity: "source"}}, Entries: []state.OwnedEntry{{Destination: destination, Kind: "link", Identity: "owned", Target: target}}}
	intact := securefs.Observation{Kind: "link", Identity: "owned", LinkTarget: "source"}
	decision, err := EvaluateRecovery(journal, op, intact, nil, &manifest, true, true)
	if err != nil || decision != RecoveryRetry {
		t.Fatalf("intact %s: %v", decision, err)
	}
	absent := securefs.Observation{Kind: "absent"}
	decision, err = EvaluateRecovery(journal, op, absent, nil, &manifest, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("uncertain deletion %s: %v", decision, err)
	}
	manifest.Generation, manifest.LastTransaction, manifest.Entries = "new", "transaction", []state.OwnedEntry{}
	decision, err = EvaluateRecovery(journal, op, absent, nil, &manifest, true, true)
	if err != nil || decision != RecoveryFinalize {
		t.Fatalf("committed deletion %s: %v", decision, err)
	}
}

func TestEvaluateRecoveryAfterManifestPublication(t *testing.T) {
	base := t.TempDir()
	destination := filepath.Join(base, "target")
	hash := strings.Repeat("a", 64)
	op := state.JournalOperation{ID: "create", Destination: destination, Action: "create", Kind: "file", Precondition: state.JournalPrecondition{Kind: "absent"}, Desired: hash, StageName: ".harness-sync-stage-" + strings.Repeat("b", 32), StagedIdentity: "installed", StageEvidenceRecorded: true}
	journal := state.Journal{Version: 1, Transaction: "transaction", PlanID: strings.Repeat("c", 64), ManifestGeneration: "old", Operations: []state.JournalOperation{op}}
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "new", LastTransaction: "transaction", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: filepath.Join(base, "source"), Identity: "source"}}, Entries: []state.OwnedEntry{{Destination: destination, Kind: "file", Identity: "installed", ContentSHA256: hash}}}
	actual := securefs.Observation{Kind: "file", Identity: "installed", ContentSHA256: hash}
	decision, err := EvaluateRecovery(journal, op, actual, nil, &manifest, true, false)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("unverified aliases %s: %v", decision, err)
	}
	decision, err = EvaluateRecovery(journal, op, actual, nil, &manifest, true, true)
	if err != nil || decision != RecoveryFinalize {
		t.Fatalf("committed %s: %v", decision, err)
	}
	actual.Identity = "foreign"
	decision, err = EvaluateRecovery(journal, op, actual, nil, &manifest, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("foreign replacement %s: %v", decision, err)
	}
}
