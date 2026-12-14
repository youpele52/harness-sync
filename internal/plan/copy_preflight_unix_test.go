//go:build darwin || linux

package plan

import (
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/state"
)

func TestWindowsCopyPreflightNeverAdoptsOrOverwritesForeignContent(t *testing.T) {
	base := t.TempDir()
	source, parent := filepath.Join(base, "source"), filepath.Join(base, "target")
	target := filepath.Join(parent, "skill")
	for _, dir := range []string{source, parent} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("same"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := SnapshotSource(source)
	if err != nil {
		t.Fatal(err)
	}
	mode, err := PreviewWindowsSkillMode(WindowsLinkEvidence{Status: "unavailable", Verified: true, DestinationRoot: parent, Evidence: "synthetic restricted-user fixture"})
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(target, "SKILL.md")
	absent := map[string]ObservedOutput{target: {}, file: {}}
	first, err := PreflightWindowsCopyTree(source, target, snapshot, mode, nil, absent, false, false)
	if err != nil || first.ReadyForApply || first.Intents.Blocked || len(first.Directories) != 1 || len(first.Intents.Operations) != 1 {
		t.Fatalf("initial %+v: %v", first, err)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("same"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(parent)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	directory, err := ObserveDestination(root, "skill", false)
	if err != nil {
		t.Fatal(err)
	}
	foreignFile, err := ObserveDestination(root, "skill/SKILL.md", false)
	if err != nil {
		t.Fatal(err)
	}
	observed := map[string]ObservedOutput{target: directory, file: foreignFile}
	foreign, err := PreflightWindowsCopyTree(source, target, snapshot, mode, nil, observed, false, false)
	if err != nil || !foreign.Intents.Blocked {
		t.Fatalf("unowned match %+v: %v", foreign, err)
	}
	fileRecord := foreignFile.Object
	fileRecord.Kind = "copy"
	ownedFile := foreignFile
	ownedFile.Object.Kind = "copy"
	observed[file] = ownedFile
	owned := []state.OwnedEntry{directory.Object, fileRecord}
	matching, err := PreflightWindowsCopyTree(source, target, snapshot, mode, owned, observed, false, false)
	if err != nil || matching.Intents.Blocked || len(matching.Intents.Unchanged) != 1 {
		t.Fatalf("owned %+v: %v", matching, err)
	}
	if err := os.WriteFile(filepath.Join(source, "SKILL.md"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err = SnapshotSource(source)
	if err != nil {
		t.Fatal(err)
	}
	update, err := PreflightWindowsCopyTree(source, target, snapshot, mode, owned, observed, false, false)
	if err != nil || update.Intents.Blocked || len(update.Intents.Operations) != 1 || update.Intents.Operations[0].Action != "update" {
		t.Fatalf("refresh %+v: %v", update, err)
	}
	if err := os.Rename(file, filepath.Join(base, "old-copy")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("same"), 0600); err != nil {
		t.Fatal(err)
	}
	replacement, err := ObserveDestination(root, "skill/SKILL.md", true)
	if err != nil {
		t.Fatal(err)
	}
	observed[file] = replacement
	conflict, err := PreflightWindowsCopyTree(source, target, snapshot, mode, owned, observed, false, false)
	if err != nil || !conflict.Intents.Blocked {
		t.Fatalf("foreign replacement %+v: %v", conflict, err)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "same" {
		t.Fatalf("foreign file changed: %v", err)
	}
}
