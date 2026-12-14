//go:build darwin || linux

package transaction

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

func fixtureLinkRequest(t *testing.T, backend *fixtureBackend, source, sourceName, txn, previous, next string, operations []state.JournalOperation, prune bool) Request {
	t.Helper()
	snapshot, identity, err := plan.SnapshotSourceWithIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	approved := make([]plan.ApprovedOperation, 0, len(operations))
	work := make([]Work, 0, len(operations))
	for i, op := range operations {
		approved = append(approved, plan.ApprovedOperation{Target: "codex", Sequence: i, ID: op.ID, Destination: op.Destination, Action: op.Action, Kind: op.Kind, Precondition: op.Precondition, Desired: op.Desired, StageName: op.StageName})
		work = append(work, Work{Target: "codex", OperationID: op.ID})
	}
	input := plan.ApprovalInput{Source: sourceName, SourceRoot: source, SourceRootIdentity: identity, ManifestGeneration: previous, Inventory: snapshot, Destinations: []plan.Entry{{Path: backend.targetRoot, Value: "fixture-target"}}, Operations: approved, Prune: prune}
	id, err := plan.ApprovalID(input)
	if err != nil {
		t.Fatal(err)
	}
	return Request{Input: input, ReviewedPlanID: id, Journal: state.Journal{Version: 2, Transaction: txn, PlanID: id, ManifestGeneration: previous, Operations: operations}, Work: work, SourceRoots: []state.SourceRoot{{Path: source, Identity: identity}}, NextGeneration: next, Workers: 2}
}

func TestFixtureOwnedLinksSwitchAndExplicitPrune(t *testing.T) {
	backend := newFixtureBackend(t)
	sourceA, sourceB := filepath.Join(backend.base, "source-a"), filepath.Join(backend.base, "source-b")
	for _, dir := range []string{filepath.Join(sourceA, "skills", "portable"), filepath.Join(sourceA, "skills", "stale"), filepath.Join(sourceB, "skills", "portable")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for file, contents := range map[string]string{filepath.Join(sourceA, "skills", "portable", "SKILL.md"): "old portable", filepath.Join(sourceA, "skills", "stale", "SKILL.md"): "old stale", filepath.Join(sourceB, "skills", "portable", "SKILL.md"): "new portable"} {
		if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	originalA, err := plan.SnapshotSource(sourceA)
	if err != nil {
		t.Fatal(err)
	}
	originalB, err := plan.SnapshotSource(sourceB)
	if err != nil {
		t.Fatal(err)
	}
	portable, stale := filepath.Join(backend.targetRoot, "portable"), filepath.Join(backend.targetRoot, "stale")
	firstOps := []state.JournalOperation{
		{ID: "portable", Destination: portable, Action: "create", Kind: "link", Precondition: state.JournalPrecondition{Kind: "absent"}, Desired: filepath.Join(sourceA, "skills", "portable"), StageName: ".harness-sync-stage-" + strings.Repeat("a", 32)},
		{ID: "stale", Destination: stale, Action: "create", Kind: "link", Precondition: state.JournalPrecondition{Kind: "absent"}, Desired: filepath.Join(sourceA, "skills", "stale"), StageName: ".harness-sync-stage-" + strings.Repeat("b", 32)},
	}
	first := fixtureLinkRequest(t, backend, sourceA, "opencode", "first", "absent", "generation-1", firstOps, false)
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, first); err != nil {
		t.Fatal(err)
	}
	prior, err := backend.LoadManifest()
	if err != nil || prior == nil || len(prior.Entries) != 2 {
		t.Fatalf("prior %+v: %v", prior, err)
	}
	var oldPortable, oldStale state.OwnedEntry
	for _, item := range prior.Entries {
		if item.Destination == portable {
			oldPortable = item
		}
		if item.Destination == stale {
			oldStale = item
		}
	}
	retarget := state.JournalOperation{ID: "portable", Destination: portable, Action: "replace", Kind: "link", Precondition: state.JournalPrecondition{Kind: "link", Identity: oldPortable.Identity, Target: oldPortable.Target}, Desired: filepath.Join(sourceB, "skills", "portable"), StageName: ".harness-sync-stage-" + strings.Repeat("c", 32)}
	second := fixtureLinkRequest(t, backend, sourceB, "claude-code", "second", prior.Generation, "generation-2", []state.JournalOperation{retarget}, false)
	second.Input.StaleRecords = []state.OwnedEntry{oldStale}
	secondID, err := plan.ApprovalID(second.Input)
	if err != nil {
		t.Fatal(err)
	}
	second.ReviewedPlanID, second.Journal.PlanID = secondID, secondID
	secondResult, err := Execute(&Permit{fixtureOnly: true}, backend, second)
	if err != nil || !reflect.DeepEqual(secondResult.Stale, []string{stale}) {
		t.Fatalf("stale reporting %+v: %v", secondResult, err)
	}
	current, err := backend.LoadManifest()
	if err != nil || current == nil || len(current.Entries) != 2 {
		t.Fatalf("after switch %+v: %v", current, err)
	}
	if link, err := os.Readlink(stale); err != nil || link != oldStale.Target {
		t.Fatalf("stale link changed without prune: %s %v", link, err)
	}
	deleteOp := state.JournalOperation{ID: "stale", Destination: stale, Action: "delete", Kind: "link", Precondition: state.JournalPrecondition{Kind: "link", Identity: oldStale.Identity, Target: oldStale.Target}}
	third := fixtureLinkRequest(t, backend, sourceB, "claude-code", "third", current.Generation, "generation-3", []state.JournalOperation{deleteOp}, true)
	third.Input.StaleRecords = []state.OwnedEntry{oldStale}
	thirdID, err := plan.ApprovalID(third.Input)
	if err != nil {
		t.Fatal(err)
	}
	third.ReviewedPlanID, third.Journal.PlanID = thirdID, thirdID
	thirdResult, err := Execute(&Permit{fixtureOnly: true}, backend, third)
	if err != nil || len(thirdResult.Stale) != 0 {
		t.Fatalf("prune result %+v: %v", thirdResult, err)
	}
	if _, err := os.Lstat(stale); !os.IsNotExist(err) {
		t.Fatalf("reviewed stale prune did not remove fixture link: %v", err)
	}
	if link, err := os.Readlink(portable); err != nil || link != filepath.Join(sourceB, "skills", "portable") {
		t.Fatalf("retarget %s: %v", link, err)
	}
	afterA, err := plan.SnapshotSource(sourceA)
	if err != nil {
		t.Fatal(err)
	}
	afterB, err := plan.SnapshotSource(sourceB)
	if err != nil || !reflect.DeepEqual(originalA, afterA) || !reflect.DeepEqual(originalB, afterB) {
		t.Fatalf("source bytes or modes changed: %v", err)
	}
}
