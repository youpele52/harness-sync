package state

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseJournalRequiresCompletionProvenance(t *testing.T) {
	root := t.TempDir()
	op := JournalOperation{ID: "one", Destination: filepath.Join(root, "agent"), Action: "create", Kind: "file", Precondition: JournalPrecondition{Kind: "absent"}, StageName: ".harness-sync-stage-" + strings.Repeat("c", 32), Desired: strings.Repeat("a", 64)}
	journal := Journal{Version: 1, Transaction: "fixture", PlanID: strings.Repeat("b", 64), ManifestGeneration: "absent", Operations: []JournalOperation{op}}
	encode := func(j Journal) []byte {
		data, err := json.Marshal(j)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if _, err := ParseJournal(encode(journal)); err != nil {
		t.Fatal(err)
	}
	journal.Operations[0].Precondition.Identity = "unexpected"
	if _, err := ParseJournal(encode(journal)); err == nil {
		t.Fatal("ambiguous absent precondition accepted")
	}
	journal.Operations[0].Precondition.Identity = ""
	journal.Operations[0].CompletionRecorded = true
	if _, err := ParseJournal(encode(journal)); err == nil {
		t.Fatal("completion without staged identity accepted")
	}
	journal.Operations[0].CompletionRecorded = false
	journal.Operations[0].StagedIdentity = "fixture-id"
	if _, err := ParseJournal(encode(journal)); err == nil {
		t.Fatal("staged identity without recorded evidence accepted")
	}
	journal.Operations[0].CompletionRecorded = true
	journal.Operations[0].StageEvidenceRecorded = true
	if _, err := ParseJournal(encode(journal)); err != nil {
		t.Fatal(err)
	}
	journal.Operations[0].Action = "delete"
	journal.Operations[0].StageName = ""
	journal.Operations[0].Precondition = JournalPrecondition{Kind: "file", Identity: "old-id", ContentSHA256: strings.Repeat("c", 64)}
	journal.Operations[0].Desired = ""
	if _, err := ParseJournal(encode(journal)); err == nil {
		t.Fatal("uncertain deletion accepted")
	}
}

func TestParseJournalDirectoryOperationsFailClosed(t *testing.T) {
	root := t.TempDir()
	op := JournalOperation{ID: "dir", Destination: filepath.Join(root, "view"), Action: "create", Kind: "directory", Precondition: JournalPrecondition{Kind: "absent"}, StageName: ".harness-sync-stage-" + strings.Repeat("c", 32), Desired: "directory"}
	journal := Journal{Version: 1, Transaction: "fixture", PlanID: strings.Repeat("b", 64), ManifestGeneration: "absent", Operations: []JournalOperation{op}}
	encode := func() []byte {
		data, err := json.Marshal(journal)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if _, err := ParseJournal(encode()); err != nil {
		t.Fatal(err)
	}
	journal.Operations[0].Desired = "not-directory"
	if _, err := ParseJournal(encode()); err == nil {
		t.Fatal("invalid directory result accepted")
	}
	journal.Operations[0] = op
	journal.Operations[0].Action = "replace"
	journal.Operations[0].Precondition = JournalPrecondition{Kind: "directory", Identity: "old"}
	if _, err := ParseJournal(encode()); err == nil {
		t.Fatal("directory replacement accepted")
	}
	journal.Operations[0].Action = "delete"
	journal.Operations[0].Desired = ""
	journal.Operations[0].StageName = ""
	if _, err := ParseJournal(encode()); err != nil {
		t.Fatal(err)
	}
	journal.Operations[0].Precondition.Target = filepath.Join(root, "unexpected")
	if _, err := ParseJournal(encode()); err == nil {
		t.Fatal("directory target field accepted")
	}
}

func TestParseJournalRejectsAmbiguousOrDuplicateOperations(t *testing.T) {
	root := t.TempDir()
	op := JournalOperation{ID: "one", Destination: filepath.Join(root, "item"), Action: "create", Kind: "link", Precondition: JournalPrecondition{Kind: "absent"}, StageName: ".harness-sync-stage-" + strings.Repeat("c", 32), Desired: filepath.Join(root, "source")}
	journal := Journal{Version: 1, Transaction: "fixture", PlanID: strings.Repeat("b", 64), ManifestGeneration: "absent", Operations: []JournalOperation{op, op}}
	data, err := json.Marshal(journal)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseJournal(data); err == nil {
		t.Fatal("duplicate operation accepted")
	}
	if _, err := ParseJournal([]byte(`{"version":1,"version":1}`)); err == nil {
		t.Fatal("duplicate JSON key accepted")
	}
}
