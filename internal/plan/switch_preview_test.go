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
