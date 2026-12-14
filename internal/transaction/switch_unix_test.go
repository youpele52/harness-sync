//go:build darwin || linux

package transaction

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

func fixtureFollowupRequest(t *testing.T, b *fixtureBackend, source string, prior *state.Manifest, op state.JournalOperation, prune bool) Request {
	t.Helper()
	snapshot, identity, err := plan.SnapshotSourceWithIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	input := plan.ApprovalInput{Source: "claude-code", SourceRoot: source, SourceRootIdentity: identity, ManifestGeneration: prior.Generation, Inventory: snapshot, Destinations: []plan.Entry{{Path: b.targetRoot, Value: "fixture-target"}}, Prune: prune, Operations: []plan.ApprovedOperation{{Target: "claude-code", Sequence: 0, ID: op.ID, Destination: op.Destination, Action: op.Action, Kind: op.Kind, Precondition: op.Precondition, Desired: op.Desired, StageName: op.StageName}}}
	id, err := plan.ApprovalID(input)
	if err != nil {
		t.Fatal(err)
	}
	return Request{Input: input, ReviewedPlanID: id, Journal: state.Journal{Version: 2, Transaction: "second-txn", PlanID: id, ManifestGeneration: prior.Generation, Operations: []state.JournalOperation{op}}, Work: []Work{{Target: "claude-code", OperationID: op.ID}}, SourceRoots: []state.SourceRoot{{Path: source, Identity: identity}}, NextGeneration: "generation-2", Workers: 2}
}

func TestFixtureSecondApplySwitchesOwnedOutputAndPreservesOtherRecords(t *testing.T) {
	backend := newFixtureBackend(t)
	first := fixtureCreateRequest(t, backend)
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, first); err != nil {
		t.Fatal(err)
	}
	prior, err := backend.LoadManifest()
	if err != nil || prior == nil {
		t.Fatal(err)
	}
	otherRoot := filepath.Join(backend.base, "unselected")
	if err := os.Mkdir(otherRoot, 0700); err != nil {
		t.Fatal(err)
	}
	otherPath := filepath.Join(otherRoot, "user-owned-record")
	if err := os.WriteFile(otherPath, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	other, err := backend.observe(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	otherRecord := state.OwnedEntry{Destination: otherPath, Kind: "file", Identity: other.Identity, ContentSHA256: other.ContentSHA256}
	prior.Entries = append(prior.Entries, otherRecord)
	encoded, err := json.Marshal(prior)
	if err != nil {
		t.Fatal(err)
	}
	if err := backend.atomicFixtureWrite("manifest.json", encoded); err != nil {
		t.Fatal(err)
	}
	newSource := filepath.Join(backend.base, "source-b")
	if err := os.Mkdir(newSource, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newSource, "input"), []byte("new source"), 0600); err != nil {
		t.Fatal(err)
	}
	payload := []byte("new generated fixture")
	hash := fixtureHash(payload)
	backend.payloads[hash] = payload
	old := prior.Entries[0]
	op := state.JournalOperation{ID: "agent", Destination: old.Destination, Action: "replace", Kind: "file", Precondition: state.JournalPrecondition{Kind: "file", Identity: old.Identity, ContentSHA256: old.ContentSHA256}, Desired: hash, StageName: ".harness-sync-stage-" + strings.Repeat("b", 32)}
	request := fixtureFollowupRequest(t, backend, newSource, prior, op, false)
	result, err := Execute(&Permit{fixtureOnly: true}, backend, request)
	if err != nil || result.Status != "complete" {
		t.Fatalf("second apply %+v: %v", result, err)
	}
	current, err := backend.LoadManifest()
	if err != nil || current == nil || current.LastAppliedSource != "claude-code" || current.LastTransaction != "second-txn" || len(current.Entries) != 2 {
		t.Fatalf("manifest %+v: %v", current, err)
	}
	foundOther := false
	for _, entry := range current.Entries {
		if entry.Destination == otherPath {
			foundOther = reflect.DeepEqual(entry, otherRecord)
		}
	}
	if !foundOther {
		t.Fatal("unselected ownership record changed")
	}
	for file, want := range map[string]string{filepath.Join(first.Input.SourceRoot, "input"): "source bytes", filepath.Join(newSource, "input"): "new source", otherPath: "unchanged", op.Destination: "new generated fixture"} {
		if data, err := os.ReadFile(file); err != nil || string(data) != want {
			t.Fatalf("file %s changed unexpectedly: %v", file, err)
		}
	}
}
