package state

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestJournalAdvanceRequiresMonotonicSeparateEvidence(t *testing.T) {
	base := t.TempDir()
	initial := Journal{Version: 1, Transaction: "fixture", PlanID: strings.Repeat("b", 64), ManifestGeneration: "absent", Operations: []JournalOperation{{ID: "one", Destination: filepath.Join(base, "target"), Action: "create", Kind: "file", Precondition: JournalPrecondition{Kind: "absent"}, StageName: ".harness-sync-stage-" + strings.Repeat("c", 32), Desired: strings.Repeat("a", 64)}}}
	staged := initial
	staged.Operations = append([]JournalOperation{}, initial.Operations...)
	staged.Operations[0].StagedIdentity = "fixture-id"
	staged.Operations[0].StageEvidenceRecorded = true
	if err := ValidateJournalAdvance(initial, staged); err != nil {
		t.Fatal(err)
	}
	completed := staged
	completed.Operations = append([]JournalOperation{}, staged.Operations...)
	completed.Operations[0].CompletionRecorded = true
	if err := ValidateJournalAdvance(staged, completed); err != nil {
		t.Fatal(err)
	}
	final := completed
	final.ManifestSHA256 = strings.Repeat("d", 64)
	if err := ValidateJournalAdvance(completed, final); err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]Journal{{initial, initial}, {initial, completed}, {completed, staged}, {final, completed}} {
		if err := ValidateJournalAdvance(pair[0], pair[1]); err == nil {
			t.Fatal("invalid journal transition accepted")
		}
	}
	changed := staged
	changed.Operations = append([]JournalOperation{}, staged.Operations...)
	changed.Operations[0].StagedIdentity = "foreign"
	changed.Operations[0].CompletionRecorded = true
	if err := ValidateJournalAdvance(staged, changed); err == nil {
		t.Fatal("foreign staged identity accepted")
	}
}
