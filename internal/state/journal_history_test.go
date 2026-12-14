package state

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestJournalHistoryBindsOrderedMonotonicEvidence(t *testing.T) {
	base := t.TempDir()
	initial := Journal{Version: 1, Transaction: "fixture", PlanID: strings.Repeat("b", 64), ManifestGeneration: "absent", Operations: []JournalOperation{{ID: "one", Destination: filepath.Join(base, "target"), Action: "create", Kind: "file", Precondition: JournalPrecondition{Kind: "absent"}, StageName: ".harness-sync-stage-" + strings.Repeat("c", 32), Desired: strings.Repeat("a", 64)}}}
	initialBytes, err := json.Marshal(initial)
	if err != nil {
		t.Fatal(err)
	}
	staged := initial
	staged.Operations = append([]JournalOperation{}, initial.Operations...)
	staged.Operations[0].StagedIdentity, staged.Operations[0].StageEvidenceRecorded = "fixture-id", true
	first, err := EncodeJournalRevision(1, initialBytes, staged)
	if err != nil {
		t.Fatal(err)
	}
	completed := staged
	completed.Operations = append([]JournalOperation{}, staged.Operations...)
	completed.Operations[0].CompletionRecorded = true
	second, err := EncodeJournalRevision(2, first, completed)
	if err != nil {
		t.Fatal(err)
	}
	final := completed
	final.ManifestSHA256 = strings.Repeat("d", 64)
	third, err := EncodeJournalRevision(3, second, final)
	if err != nil {
		t.Fatal(err)
	}
	latest, err := ValidateJournalHistory(initialBytes, [][]byte{first, second, third})
	if err != nil || latest.ManifestSHA256 != final.ManifestSHA256 {
		t.Fatalf("history %+v: %v", latest, err)
	}
	for _, history := range [][][]byte{{second, first}, {first, third}, {first, second, append([]byte(" "), third...)}} {
		if _, err := ValidateJournalHistory(initialBytes, history); err == nil {
			t.Fatal("invalid or incomplete history accepted")
		}
	}
	changed := append([]byte{}, first...)
	for i := range changed {
		if changed[i] == 'b' {
			changed[i] = 'c'
			break
		}
	}
	if _, err := ValidateJournalHistory(initialBytes, [][]byte{changed, second}); err == nil {
		t.Fatal("modified predecessor accepted")
	}
	if _, err := EncodeJournalRevision(2, initialBytes, completed); err == nil {
		t.Fatal("incorrect predecessor type accepted")
	}
}
