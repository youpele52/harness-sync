package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadJournalNeverCreatesOrClearsPendingState(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	journal, err := ReadJournal(root)
	if err != nil || journal != nil {
		t.Fatalf("absent journal %+v: %v", journal, err)
	}
	fixture := Journal{Version: 1, Transaction: "fixture", PlanID: strings.Repeat("a", 64), ManifestGeneration: "absent", Operations: []JournalOperation{}}
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "pending.json")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	journal, err = ReadJournal(root)
	if err != nil || journal == nil || journal.Transaction != "fixture" {
		t.Fatalf("journal %+v: %v", journal, err)
	}
	after, err := os.ReadFile(file)
	if err != nil || string(after) != string(data) {
		t.Fatalf("journal changed: %v", err)
	}
}
