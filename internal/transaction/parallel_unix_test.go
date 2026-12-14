//go:build darwin || linux

package transaction

import (
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

func TestFixtureParallelTargetsShareOneJournalAndManifest(t *testing.T) {
	backend := newFixtureBackend(t)
	request := fixtureCreateRequest(t, backend)
	payload := []byte("second generated fixture")
	hash := fixtureHash(payload)
	backend.payloads[hash] = payload
	op := state.JournalOperation{ID: "codex-agent", Destination: filepath.Join(backend.targetRoot, "second.md"), Action: "create", Kind: "file", Precondition: state.JournalPrecondition{Kind: "absent"}, Desired: hash, StageName: ".harness-sync-stage-" + strings.Repeat("b", 32)}
	request.Journal.Operations = append(request.Journal.Operations, op)
	request.Input.Operations = append(request.Input.Operations, plan.ApprovedOperation{Target: "codex", Sequence: 0, ID: op.ID, Destination: op.Destination, Action: op.Action, Kind: op.Kind, Precondition: op.Precondition, Desired: op.Desired, StageName: op.StageName})
	request.Work = append(request.Work, Work{Target: "codex", OperationID: op.ID})
	id, err := plan.ApprovalID(request.Input)
	if err != nil {
		t.Fatal(err)
	}
	request.ReviewedPlanID, request.Journal.PlanID = id, id
	result, err := Execute(&Permit{fixtureOnly: true}, backend, request)
	if err != nil || result.Status != "complete" || len(result.Targets) != 2 {
		t.Fatalf("parallel result %+v: %v", result, err)
	}
	manifest, err := backend.LoadManifest()
	if err != nil || manifest == nil || len(manifest.Entries) != 2 {
		t.Fatalf("manifest %+v: %v", manifest, err)
	}
	if len(backend.events) == 0 || backend.events[0] != "journal" {
		t.Fatalf("initial journal not first: %v", backend.events)
	}
	manifests, publications := 0, 0
	for _, event := range backend.events {
		if strings.HasPrefix(event, "publish:") {
			if manifests != 0 {
				t.Fatalf("publication after manifest: %v", backend.events)
			}
			publications++
		}
		if event == "manifest" {
			if publications != 2 {
				t.Fatalf("manifest before all publications: %v", backend.events)
			}
			manifests++
		}
	}
	if manifests != 1 {
		t.Fatalf("expected one manifest: %v", backend.events)
	}
}
