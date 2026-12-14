//go:build darwin || linux

package plan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/state"
)

func TestInspectExistingTargetBlocksForeignAndLeavesFilesUntouched(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"state", "target", "source"} {
		if err := os.Mkdir(filepath.Join(base, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	stateRoot, err := os.OpenRoot(filepath.Join(base, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer stateRoot.Close()
	targetRoot, err := os.OpenRoot(filepath.Join(base, "target"))
	if err != nil {
		t.Fatal(err)
	}
	defer targetRoot.Close()
	foreign := filepath.Join(base, "target", "foreign.md")
	if err := os.WriteFile(foreign, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	observed, err := ObserveDestination(targetRoot, "foreign.md", false)
	if err != nil {
		t.Fatal(err)
	}
	desired := []DesiredOutput{{Destination: foreign, Kind: "file", Value: observed.Object.ContentSHA256}, {Destination: filepath.Join(base, "target", "new.md"), Kind: "file", Value: strings.Repeat("a", 64)}}
	if _, err := InspectExistingTarget(stateRoot, targetRoot, []string{filepath.Join(base, "source")}, desired, nil, false, false); err == nil {
		t.Fatal("unscoped target inspection accepted")
	}
	preview, err := InspectExistingTarget(stateRoot, targetRoot, []string{filepath.Join(base, "source")}, desired, []TargetOutputScope{{Root: targetRoot.Name(), Artifact: "agent", Suffix: ".md"}}, false, false)
	if err != nil || preview.ReadyForApply || !preview.Intents.Blocked || len(preview.Intents.Conflicts) != 1 || len(preview.Intents.Operations) != 1 {
		t.Fatalf("inspection %+v: %v", preview, err)
	}
	data, err := os.ReadFile(foreign)
	if err != nil || string(data) != "foreign" {
		t.Fatalf("foreign file changed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(base, "target", "new.md")); !os.IsNotExist(err) {
		t.Fatalf("new file created: %v", err)
	}
}

func TestInspectExistingTargetChecksManifestIdentity(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"state", "target", "source"} {
		if err := os.Mkdir(filepath.Join(base, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	stateRoot, err := os.OpenRoot(filepath.Join(base, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer stateRoot.Close()
	targetRoot, err := os.OpenRoot(filepath.Join(base, "target"))
	if err != nil {
		t.Fatal(err)
	}
	defer targetRoot.Close()
	file := filepath.Join(base, "target", "agent.md")
	if err := os.WriteFile(file, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	observed, err := ObserveDestination(targetRoot, "agent.md", false)
	if err != nil {
		t.Fatal(err)
	}
	// This fixture writes a synthetic manifest; it does not prove live ownership.
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "fixture", LastTransaction: "fixture-transaction", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: filepath.Join(base, "source"), Identity: "fixture-source"}}, Entries: []state.OwnedEntry{observed.Object}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "state", "manifest.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	desired := []DesiredOutput{{Destination: file, Kind: "file", Value: observed.Object.ContentSHA256}}
	preview, err := InspectExistingTarget(stateRoot, targetRoot, []string{filepath.Join(base, "source")}, desired, []TargetOutputScope{{Root: targetRoot.Name(), Artifact: "agent", Suffix: ".md"}}, false, false)
	if err != nil || preview.Intents.Blocked || len(preview.Intents.Unchanged) != 1 || preview.ManifestGeneration != "fixture" {
		t.Fatalf("inspection %+v: %v", preview, err)
	}
	if err := os.Rename(file, filepath.Join(base, "target", "old")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	preview, err = InspectExistingTarget(stateRoot, targetRoot, []string{filepath.Join(base, "source")}, desired, []TargetOutputScope{{Root: targetRoot.Name(), Artifact: "agent", Suffix: ".md"}}, false, false)
	if err != nil || !preview.Intents.Blocked || len(preview.Intents.Conflicts) != 1 {
		t.Fatalf("foreign replacement %+v: %v", preview, err)
	}
}

func TestInspectExistingTargetStopsOnPendingJournal(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"state", "target", "source"} {
		if err := os.Mkdir(filepath.Join(base, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	pending := state.Journal{Version: 1, Transaction: "fixture", PlanID: strings.Repeat("a", 64), ManifestGeneration: "absent", Operations: []state.JournalOperation{}}
	data, err := json.Marshal(pending)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(base, "state", "pending.json")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	stateRoot, err := os.OpenRoot(filepath.Join(base, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer stateRoot.Close()
	targetRoot, err := os.OpenRoot(filepath.Join(base, "target"))
	if err != nil {
		t.Fatal(err)
	}
	defer targetRoot.Close()
	if _, err := InspectExistingTarget(stateRoot, targetRoot, []string{filepath.Join(base, "source")}, nil, []TargetOutputScope{{Root: targetRoot.Name(), Artifact: "agent", Suffix: ".md"}}, false, false); err == nil || !strings.Contains(err.Error(), "requires recovery") {
		t.Fatalf("error %v", err)
	}
	after, err := os.ReadFile(file)
	if err != nil || string(after) != string(data) {
		t.Fatalf("pending journal changed: %v", err)
	}
}
