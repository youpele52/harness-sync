package plan

import (
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func TestDirectoryRecoveryPureEvidenceRequiresExactStagedIdentity(t *testing.T) {
	base := t.TempDir()
	destination := filepath.Join(base, "view")
	op := state.JournalOperation{ID: "dir", Destination: destination, Action: "create", Kind: "directory", Precondition: state.JournalPrecondition{Kind: "absent"}, Desired: "directory", StageName: ".harness-sync-stage-" + strings.Repeat("a", 32), StagedIdentity: "fixture-id", StageEvidenceRecorded: true}
	journal := state.Journal{Version: 1, Transaction: "fixture", PlanID: strings.Repeat("b", 64), ManifestGeneration: "absent", Operations: []state.JournalOperation{op}}
	empty := true
	stage := securefs.Observation{Kind: "absent"}
	installed := securefs.Observation{Kind: "directory", Identity: "fixture-id", DirectoryEmpty: &empty}
	decision, err := EvaluateRecovery(journal, op, installed, &stage, nil, true, true)
	if err != nil || decision != RecoveryRecognize {
		t.Fatalf("exact identity %s: %v", decision, err)
	}
	installed.Identity = "foreign-id"
	decision, err = EvaluateRecovery(journal, op, installed, &stage, nil, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("foreign identity %s: %v", decision, err)
	}
	installed.Identity = "fixture-id"
	installed.DirectoryEmpty = nil
	decision, err = EvaluateRecovery(journal, op, installed, &stage, nil, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("unknown emptiness %s: %v", decision, err)
	}
}
