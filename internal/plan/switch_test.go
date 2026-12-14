package plan

import (
	"strings"
	"testing"
)

func TestSourceSwitchRequiresFreshReviewedID(t *testing.T) {
	current := strings.Repeat("a", 64)
	stale := strings.Repeat("b", 64)
	if err := ValidateSourceSwitch("opencode", "codex", false, "", current); err == nil {
		t.Fatal("unreviewed source switch accepted")
	}
	if err := ValidateSourceSwitch("opencode", "codex", false, stale, current); err == nil {
		t.Fatal("stale reviewed plan accepted")
	}
	if err := ValidateSourceSwitch("opencode", "codex", false, current, current); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSourceSwitch("codex", "codex", true, stale, current); err == nil {
		t.Fatal("stale reviewed plan accepted for same source")
	}
	if err := ValidateSourceSwitch("codex", "codex", true, "", current); err != nil {
		t.Fatal(err)
	}
	if err := ValidateSourceSwitch("codex", "codex", false, "", current); err == nil {
		t.Fatal("unverified or changed source root accepted without review")
	}
	if err := ValidateSourceSwitch("codex", "missing", false, current, current); err == nil {
		t.Fatal("unknown source accepted")
	}
}

func TestBootstrapOrPiChoiceChangesReviewedID(t *testing.T) {
	base := ApprovalInput{Source: "opencode", SourceRoot: t.TempDir(), SourceRootIdentity: "fixture-root", ManifestGeneration: "generation"}
	before, err := ApprovalID(base)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []func(*ApprovalInput){func(p *ApprovalInput) { p.Bootstrap = true }, func(p *ApprovalInput) { p.PreparePiAgents = true }} {
		updated := base
		change(&updated)
		after, err := ApprovalID(updated)
		if err != nil {
			t.Fatal(err)
		}
		if err := ValidateSourceSwitch("codex", "opencode", false, before, after); err == nil {
			t.Fatal("changed intent accepted under stale plan")
		}
	}
}
