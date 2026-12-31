package plan

import (
	"path/filepath"
	"testing"

	"harness-sync/internal/state"
)

func TestPreviewSourceTransitionDistinguishesPathAndIdentity(t *testing.T) {
	base := t.TempDir()
	first, second := filepath.Join(base, "first"), filepath.Join(base, "second")
	previous := []state.SourceRoot{{Path: first, Identity: "fixture-identity"}}
	initial, err := PreviewSourceTransition("", "codex", nil, []state.SourceRoot{{Path: first}})
	if err != nil || initial.State != "not_previously_applied" {
		t.Fatalf("initial %+v: %v", initial, err)
	}
	same, err := PreviewSourceTransition("codex", "codex", previous, []state.SourceRoot{{Path: first}})
	if err != nil || same.State != "identity_unverified" || !same.RequiresReviewedPlan {
		t.Fatalf("same %+v: %v", same, err)
	}
	matched, err := PreviewSourceTransition("codex", "codex", previous, []state.SourceRoot{{Path: first, Identity: "fixture-identity"}})
	if err != nil || matched.State != "identity_matches" || matched.RequiresReviewedPlan {
		t.Fatalf("matched %+v: %v", matched, err)
	}
	shared, err := PreviewSourceTransition("codex", "codex", previous, []state.SourceRoot{{Path: first, Identity: "fixture-identity"}, {Path: first, Identity: "fixture-identity"}})
	if err != nil || shared.State != "identity_matches" {
		t.Fatalf("shared roots %+v: %v", shared, err)
	}
	if _, err := PreviewSourceTransition("codex", "codex", previous, []state.SourceRoot{{Path: first, Identity: "fixture-identity"}, {Path: first, Identity: "different"}}); err == nil {
		t.Fatal("conflicting shared root identities accepted")
	}
	replaced, err := PreviewSourceTransition("codex", "codex", previous, []state.SourceRoot{{Path: first, Identity: "replacement"}})
	if err != nil || replaced.State != "changed" || !replaced.RequiresReviewedPlan {
		t.Fatalf("replaced %+v: %v", replaced, err)
	}
	changed, err := PreviewSourceTransition("codex", "codex", previous, []state.SourceRoot{{Path: second, Identity: "other"}})
	if err != nil || changed.State != "changed" || !changed.RequiresReviewedPlan {
		t.Fatalf("changed %+v: %v", changed, err)
	}
	changed, err = PreviewSourceTransition("codex", "opencode", previous, []state.SourceRoot{{Path: first}})
	if err != nil || changed.State != "changed" {
		t.Fatalf("source switch %+v: %v", changed, err)
	}
}

func TestTransitionFromARetiredSourceIsAnOrdinaryChange(t *testing.T) {
	base := t.TempDir()
	previous := []state.SourceRoot{{Path: filepath.Join(base, "gone"), Identity: "old"}}
	current := []state.SourceRoot{{Path: base, Identity: "new"}}
	changed, err := PreviewSourceTransition("cursor", "codex", previous, current)
	if err != nil || changed.State != "changed" || !changed.RequiresReviewedPlan {
		t.Fatalf("%+v %v", changed, err)
	}
	for _, names := range [][2]string{{"codex", "cursor"}, {"unknown", "codex"}} {
		if _, err := PreviewSourceTransition(names[0], names[1], previous, current); err == nil {
			t.Errorf("accepted %v", names)
		}
	}
}

func TestPreviewSourceTransitionAcceptsOnlyANewDeviceNumber(t *testing.T) {
	path := t.TempDir()
	previous := []state.SourceRoot{{Path: path, Identity: "linux:1:2:3:4:5"}}
	for identity, want := range map[string]string{"linux:8:9:3:4:5": "identity_matches", "linux:8:9:7:4:5": "changed", "linux:1:2:7:4:5": "changed"} {
		got, err := PreviewSourceTransition("codex", "codex", previous, []state.SourceRoot{{Path: path, Identity: identity}})
		if err != nil || got.State != want || got.RequiresReviewedPlan != (want == "changed") {
			t.Errorf("%s: %+v %v", identity, got, err)
		}
	}
}
