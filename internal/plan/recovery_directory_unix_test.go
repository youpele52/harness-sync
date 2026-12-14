//go:build darwin || linux

package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func TestDirectoryDeleteRecoveryNeverInfersCompletionFromAbsence(t *testing.T) {
	base := t.TempDir()
	directory := filepath.Join(base, "view")
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	observed, err := ObserveRecoveryDirectory(root, "view")
	if err != nil {
		t.Fatal(err)
	}
	op := state.JournalOperation{ID: "delete", Destination: directory, Action: "delete", Kind: "directory", Precondition: state.JournalPrecondition{Kind: "directory", Identity: observed.Identity}}
	journal := state.Journal{Version: 1, Transaction: "fixture", PlanID: strings.Repeat("b", 64), ManifestGeneration: "previous", Operations: []state.JournalOperation{op}}
	decision, err := EvaluateRecovery(journal, op, observed, nil, nil, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("missing pre-state manifest accepted: %s %v", decision, err)
	}
	manifest := &state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "previous", LastTransaction: "older", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: base, Identity: "source"}}, Entries: []state.OwnedEntry{{Destination: directory, Kind: "directory", Identity: observed.Identity}}}
	decision, err = EvaluateRecovery(journal, op, observed, nil, manifest, true, true)
	if err != nil || decision != RecoveryRetry {
		t.Fatalf("empty prestate %s: %v", decision, err)
	}
	absent := securefs.Observation{Kind: "absent"}
	decision, err = EvaluateRecovery(journal, op, absent, nil, manifest, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("uncertain delete %s: %v", decision, err)
	}
	manifest.Generation, manifest.LastTransaction, manifest.Entries = "next", "fixture", []state.OwnedEntry{}
	decision, err = EvaluateRecovery(journal, op, absent, nil, manifest, true, true)
	if err != nil || decision != RecoveryFinalize {
		t.Fatalf("committed delete %s: %v", decision, err)
	}
}

func TestDirectoryRecoveryRequiresDurableIdentityAndEmptyObservation(t *testing.T) {
	base := t.TempDir()
	stageName := ".harness-sync-stage-" + strings.Repeat("a", 32)
	stagePath, destination := filepath.Join(base, stageName), filepath.Join(base, "view")
	if err := os.Mkdir(stagePath, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	stage, err := ObserveRecoveryDirectory(root, stageName)
	if err != nil || stage.DirectoryEmpty == nil || !*stage.DirectoryEmpty {
		t.Fatalf("stage %+v: %v", stage, err)
	}
	op := state.JournalOperation{ID: "dir", Destination: destination, Action: "create", Kind: "directory", Precondition: state.JournalPrecondition{Kind: "absent"}, Desired: "directory", StageName: stageName, StagedIdentity: stage.Identity, StageEvidenceRecorded: true}
	journal := state.Journal{Version: 1, Transaction: "fixture", PlanID: strings.Repeat("b", 64), ManifestGeneration: "absent", Operations: []state.JournalOperation{op}}
	absent := securefs.Observation{Kind: "absent"}
	unknown := stage
	unknown.DirectoryEmpty = nil
	decision, err := EvaluateRecovery(journal, op, absent, &unknown, nil, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("unknown emptiness %s: %v", decision, err)
	}
	decision, err = EvaluateRecovery(journal, op, absent, &stage, nil, true, true)
	if err != nil || decision != RecoveryRetry {
		t.Fatalf("retry %s: %v", decision, err)
	}
	if err := os.Rename(stagePath, destination); err != nil {
		t.Fatal(err)
	}
	installed, err := ObserveRecoveryDirectory(root, "view")
	if err != nil {
		t.Fatal(err)
	}
	decision, err = EvaluateRecovery(journal, op, installed, &absent, nil, true, true)
	if err != nil || decision != RecoveryRecognize {
		t.Fatalf("recognize %s: %v", decision, err)
	}
	if err := os.WriteFile(filepath.Join(destination, "foreign"), []byte("user"), 0600); err != nil {
		t.Fatal(err)
	}
	nonempty, err := ObserveRecoveryDirectory(root, "view")
	if err != nil {
		t.Fatal(err)
	}
	decision, err = EvaluateRecovery(journal, op, nonempty, &absent, nil, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("nonempty %s: %v", decision, err)
	}
	if _, err := os.Stat(filepath.Join(destination, "foreign")); err != nil {
		t.Fatalf("foreign entry changed: %v", err)
	}
	if err := os.Rename(destination, filepath.Join(base, "original-view")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(destination, 0700); err != nil {
		t.Fatal(err)
	}
	foreignDirectory, err := ObserveRecoveryDirectory(root, "view")
	if err != nil {
		t.Fatal(err)
	}
	decision, err = EvaluateRecovery(journal, op, foreignDirectory, &absent, nil, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("foreign replacement %s: %v", decision, err)
	}
}
