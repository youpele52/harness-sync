//go:build darwin || linux

package transaction

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

func fixtureCreateRequest(t *testing.T, b *fixtureBackend) Request {
	t.Helper()
	source := filepath.Join(b.base, "source")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "input"), []byte("source bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, identity, err := plan.SnapshotSourceWithIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("generated fixture")
	hash := fixtureHash(payload)
	b.payloads[hash] = payload
	op := state.JournalOperation{ID: "agent", Destination: filepath.Join(b.targetRoot, "agent.md"), Action: "create", Kind: "file", Precondition: state.JournalPrecondition{Kind: "absent"}, Desired: hash, StageName: ".harness-sync-stage-" + strings.Repeat("a", 32)}
	input := plan.ApprovalInput{Source: "opencode", SourceRoot: source, SourceRootIdentity: identity, ManifestGeneration: "absent", Inventory: snapshot, Destinations: []plan.Entry{{Path: b.targetRoot, Value: "fixture-target"}}, Operations: []plan.ApprovedOperation{{Target: "claude-code", Sequence: 0, ID: op.ID, Destination: op.Destination, Action: op.Action, Kind: op.Kind, Precondition: op.Precondition, Desired: op.Desired, StageName: op.StageName}}}
	id, err := plan.ApprovalID(input)
	if err != nil {
		t.Fatal(err)
	}
	journal := state.Journal{Version: 2, Transaction: "fixture-txn", PlanID: id, ManifestGeneration: "absent", Operations: []state.JournalOperation{op}}
	return Request{Input: input, ReviewedPlanID: id, Journal: journal, Work: []Work{{Target: "claude-code", OperationID: op.ID}}, SourceRoots: []state.SourceRoot{{Path: source, Identity: identity}}, NextGeneration: "generation-1", Workers: 2}
}

func TestFixtureTransactionPersistsAndVerifiesBeforeClearing(t *testing.T) {
	backend := newFixtureBackend(t)
	request := fixtureCreateRequest(t, backend)
	if _, err := Execute(nil, backend, request); err == nil {
		t.Fatal("missing permit accepted")
	}
	result, err := Execute(&Permit{fixtureOnly: true}, backend, request)
	if err != nil || result.Status != "complete" || len(result.Targets) != 1 || result.Targets[0].Status != "complete" {
		t.Fatalf("result %+v: %v", result, err)
	}
	data, err := os.ReadFile(request.Journal.Operations[0].Destination)
	if err != nil || string(data) != "generated fixture" {
		t.Fatalf("target %q: %v", data, err)
	}
	manifest, err := backend.LoadManifest()
	if err != nil || manifest == nil || manifest.LastTransaction != request.Journal.Transaction || len(manifest.Entries) != 1 {
		t.Fatalf("manifest %+v: %v", manifest, err)
	}
	if pending, err := backend.LoadJournal(); err != nil || pending != nil {
		t.Fatalf("pending %+v: %v", pending, err)
	}
	want := []string{"journal", "stage:agent", "journal", "publish:agent", "journal", "journal", "manifest", "cleanup", "clear"}
	if !reflect.DeepEqual(backend.events, want) {
		t.Fatalf("ordering %v", backend.events)
	}
	if source, err := os.ReadFile(filepath.Join(request.Input.SourceRoot, "input")); err != nil || string(source) != "source bytes" {
		t.Fatalf("source changed: %v", err)
	}
}

func TestFixtureNoOpDoesNotPublishJournalOrManifest(t *testing.T) {
	backend := newFixtureBackend(t)
	request := fixtureCreateRequest(t, backend)
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err != nil {
		t.Fatal(err)
	}
	prior, err := backend.LoadManifest()
	if err != nil || prior == nil {
		t.Fatal(err)
	}
	request.Input.ManifestGeneration = prior.Generation
	request.Input.Operations = nil
	id, err := plan.ApprovalID(request.Input)
	if err != nil {
		t.Fatal(err)
	}
	request.ReviewedPlanID = id
	request.Journal = state.Journal{Version: 2, Transaction: "noop-txn", PlanID: id, ManifestGeneration: prior.Generation, Operations: []state.JournalOperation{}}
	request.Work = nil
	request.NextGeneration = "generation-2"
	before := append([]string{}, backend.events...)
	result, err := Execute(&Permit{fixtureOnly: true}, backend, request)
	if err != nil || result.Status != "no_op" || !reflect.DeepEqual(before, backend.events) {
		t.Fatalf("no-op %+v events %v: %v", result, backend.events, err)
	}
}

func TestFixtureTransactionStopsWhenJournalEvidenceDriftsBeforePublish(t *testing.T) {
	backend := newFixtureBackend(t)
	request := fixtureCreateRequest(t, backend)
	backend.fail = "journal-prepublish-drift"
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err == nil || !strings.Contains(err.Error(), "journal changed") {
		t.Fatalf("journal drift accepted: %v", err)
	}
	if _, err := os.Lstat(request.Journal.Operations[0].Destination); !os.IsNotExist(err) {
		t.Fatalf("target published after journal drift: %v", err)
	}
	pending, err := backend.LoadJournal()
	if err != nil || pending == nil || !pending.Operations[0].StageEvidenceRecorded {
		t.Fatalf("staged evidence not retained: %+v %v", pending, err)
	}
}

func TestFixtureTransactionRejectsUnreviewedSourceRoots(t *testing.T) {
	backend := newFixtureBackend(t)
	request := fixtureCreateRequest(t, backend)
	request.SourceRoots = append(request.SourceRoots, state.SourceRoot{Path: filepath.Join(backend.base, "unreviewed"), Identity: "foreign"})
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err == nil {
		t.Fatal("unreviewed source root accepted")
	}
	if pending, err := backend.LoadJournal(); err != nil || pending != nil {
		t.Fatalf("journal written before source validation: %+v %v", pending, err)
	}
}

func TestFixtureTransactionRejectsUnboundJournalOperation(t *testing.T) {
	backend := newFixtureBackend(t)
	request := fixtureCreateRequest(t, backend)
	request.Journal.Operations[0].Desired = strings.Repeat("f", 64)
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err == nil {
		t.Fatal("unreviewed desired output accepted")
	}
	if pending, err := backend.LoadJournal(); err != nil || pending != nil {
		t.Fatalf("journal written before validation: %+v %v", pending, err)
	}
}

func TestTransactionRejectsJournalOverCapacityBeforeBackendMutation(t *testing.T) {
	backend := newFixtureBackend(t)
	request := fixtureCreateRequest(t, backend)
	const operationCount = state.MaxJournalOperations
	operations := make([]state.JournalOperation, operationCount)
	approved := make([]plan.ApprovedOperation, operationCount)
	work := make([]Work, operationCount)
	for i := 0; i < operationCount; i++ {
		id := fmt.Sprintf("op-%05d", i)
		destination := filepath.Join(backend.targetRoot, fmt.Sprintf("asset-%05d", i))
		stage := fmt.Sprintf(".harness-sync-stage-%032x", i)
		op := state.JournalOperation{ID: id, Destination: destination, Action: "create", Kind: "file", Precondition: state.JournalPrecondition{Kind: "absent"}, Desired: strings.Repeat("a", 64), StageName: stage}
		operations[i], approved[i] = op, plan.ApprovedOperation{Target: "claude-code", Sequence: i, ID: id, Destination: destination, Action: op.Action, Kind: op.Kind, Precondition: op.Precondition, Desired: op.Desired, StageName: stage}
		work[i] = Work{Target: "claude-code", OperationID: id}
	}
	request.Input.Operations = approved
	id, err := plan.ApprovalID(request.Input)
	if err != nil {
		t.Fatal(err)
	}
	request.ReviewedPlanID, request.Journal.PlanID = id, id
	request.Journal.Operations, request.Work = operations, work
	if _, err := Execute(&Permit{fixtureOnly: true}, backend, request); err == nil || !strings.Contains(err.Error(), "capacity preflight") {
		t.Fatalf("over-capacity request was not rejected by preflight: %v", err)
	}
	if len(backend.events) != 0 {
		t.Fatalf("backend mutated before capacity rejection: %v", backend.events)
	}
	if journal, err := backend.LoadJournal(); err != nil || journal != nil {
		t.Fatalf("journal created before capacity rejection: %+v %v", journal, err)
	}
}
