package plan

import (
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/state"
)

func TestBuildIntentsDoesNotAdoptForeignMatches(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	foreign := filepath.Join(root, "foreign")
	target := filepath.Join(root, "source")
	desired := []DesiredOutput{{Destination: first, Kind: "link", Value: target}, {Destination: foreign, Kind: "link", Value: target}}
	observed := map[string]ObservedOutput{first: {}, foreign: {Exists: true, Object: state.OwnedEntry{Destination: foreign, Kind: "link", Identity: "foreign", Target: target}}}
	preview, err := BuildIntents(desired, nil, observed, false, false)
	if err != nil || !preview.Blocked || len(preview.Operations) != 1 || len(preview.Conflicts) != 1 || preview.Conflicts[0].Destination != foreign {
		t.Fatalf("preview %+v: %v", preview, err)
	}
	if preview.Operations[0].Precondition.Kind != "absent" {
		t.Fatal("missing absent precondition")
	}
	if operations, err := preview.ReadyOperations(); err == nil || len(operations) != 0 {
		t.Fatal("conflict allowed operations")
	}
}

func TestBuildIntentsRequiresOwnedIdentityForRetargetAndPrune(t *testing.T) {
	root := t.TempDir()
	link := filepath.Join(root, "owned")
	stale := filepath.Join(root, "stale")
	oldTarget, newTarget := filepath.Join(root, "old"), filepath.Join(root, "new")
	record := state.OwnedEntry{Destination: link, Kind: "link", Identity: "id", Target: oldTarget}
	staleRecord := state.OwnedEntry{Destination: stale, Kind: "file", Identity: "stale-id", ContentSHA256: strings.Repeat("a", 64)}
	observed := map[string]ObservedOutput{link: {Exists: true, Object: record}, stale: {Exists: true, Object: staleRecord}}
	desired := []DesiredOutput{{Destination: link, Kind: "link", Value: newTarget}}
	ownership := []state.OwnedEntry{record, staleRecord}
	preview, err := BuildIntents(desired, ownership, observed, false, false)
	if err != nil || !preview.Blocked || len(preview.Stale) != 1 || len(preview.Operations) != 0 {
		t.Fatalf("unapproved preview %+v: %v", preview, err)
	}
	preview, err = BuildIntents(desired, ownership, observed, true, true)
	if err != nil || preview.Blocked || len(preview.Operations) != 2 || preview.Operations[0].Action != "update" || preview.Operations[1].Action != "remove" {
		t.Fatalf("approved preview %+v: %v", preview, err)
	}
	if preview.Operations[0].Precondition.Identity != record.Identity || preview.Operations[0].Precondition.Target != oldTarget || preview.Operations[1].Precondition.ContentSHA256 != staleRecord.ContentSHA256 {
		t.Fatalf("missing preconditions: %+v", preview.Operations)
	}
	operations, err := preview.ReadyOperations()
	if err != nil || len(operations) != 2 {
		t.Fatalf("ready operations %+v: %v", operations, err)
	}
	operations[0].Action = "changed"
	if preview.Operations[0].Action != "update" {
		t.Fatal("caller modified preview")
	}
	foreign := staleRecord
	foreign.Identity = "foreign"
	observed[stale] = ObservedOutput{Exists: true, Object: foreign}
	preview, err = BuildIntents(desired, ownership, observed, true, true)
	if err != nil || !preview.Blocked || len(preview.Conflicts) != 1 {
		t.Fatalf("drift preview %+v: %v", preview, err)
	}
}

func TestBuildIntentsRejectsMissingPreconditionsAndSettingsDeletion(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "item")
	if _, err := BuildIntents([]DesiredOutput{{Destination: path, Kind: "file", Value: strings.Repeat("a", 64)}}, nil, nil, false, false); err == nil {
		t.Fatal("missing observation accepted")
	}
	if _, err := BuildIntents(nil, []state.OwnedEntry{{Destination: path, Kind: "settings-entry", Identity: "id"}}, map[string]ObservedOutput{path: {}}, true, false); err == nil {
		t.Fatal("settings file deletion planned")
	}
}
