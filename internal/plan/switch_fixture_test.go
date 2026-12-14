package plan

import (
	"os"
	"path/filepath"
	"testing"
)

// This fixture composes read-only primitives; it is not a sync or recovery test.
func TestSourceSwitchFixtureRejectsChangedSourceAfterPreview(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, ".agents", "skills")
	target := filepath.Join(root, ".config", "opencode", "skills")
	skillDir := filepath.Join(source, "example")
	if err := os.MkdirAll(skillDir, 0700); err != nil {
		t.Fatal(err)
	}
	definition := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(definition, []byte("independent original"), 0600); err != nil {
		t.Fatal(err)
	}
	inventory, err := SnapshotSource(source)
	if err != nil {
		t.Fatal(err)
	}
	intents, err := SkillLinkIntents(source, target, []string{"example"})
	if err != nil {
		t.Fatal(err)
	}
	observed := map[string]ObservedOutput{intents[0].Destination: {}}
	preview, err := BuildIntents(intents, nil, observed, false, true)
	if err != nil || preview.Blocked || len(preview.Operations) != 1 {
		t.Fatalf("preview %+v: %v", preview, err)
	}
	input := ApprovalInput{Source: "codex", SourceRoot: filepath.Join(root, ".codex"), SourceRootIdentity: "fixture-root", SourceRoots: []Entry{{Path: source, Value: "fixture-source-root"}}, Inventory: inventory, Destinations: []Entry{{Path: target, Value: "fixture-target-root"}}, Preconditions: []Entry{{Path: intents[0].Destination, Value: "absent"}}, ManifestGeneration: "previous"}
	reviewed, err := ApprovalID(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(definition, []byte("changed original"), 0600); err != nil {
		t.Fatal(err)
	}
	input.Inventory, err = SnapshotSource(source)
	if err != nil {
		t.Fatal(err)
	}
	recomputed, err := ApprovalID(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateSourceSwitch("opencode", "codex", false, reviewed, recomputed); err == nil {
		t.Fatal("stale source switch accepted")
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("target modified: %v", err)
	}
}
