//go:build darwin || linux

package plan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func TestCommittedDirectoryRecoveryRequiresReviewedOwnedChildren(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	statePath, targetRoot, source := filepath.Join(base, "state"), filepath.Join(base, "pi"), filepath.Join(base, "source")
	view := PiFilteredViewPath(statePath, targetRoot)
	userRoot := filepath.Join(base, "user-skills")
	if err := os.MkdirAll(filepath.Join(userRoot, "custom"), 0700); err != nil {
		t.Fatal(err)
	}
	userFile := filepath.Join(userRoot, "custom", "SKILL.md")
	if err := os.WriteFile(userFile, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(view, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "skill"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(targetRoot, 0700); err != nil {
		t.Fatal(err)
	}
	settings, err := json.Marshal(map[string]any{"skills": []string{view, userRoot}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(targetRoot, "settings.json"), settings, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(source, "skill"), filepath.Join(view, "skill")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(statePath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	stateIdentity, err := securefs.RootIdentity(root)
	if err != nil {
		t.Fatal(err)
	}
	piRoot, err := os.OpenRoot(targetRoot)
	if err != nil {
		t.Fatal(err)
	}
	piIdentity, err := securefs.RootIdentity(piRoot)
	if err != nil {
		piRoot.Close()
		t.Fatal(err)
	}
	settingsObserved, err := ObserveDestination(piRoot, "settings.json", false)
	piRoot.Close()
	if err != nil {
		t.Fatal(err)
	}
	shared := filepath.Join(home, ".agents", "skills")
	sharedResolved, err := ResolvePath(shared)
	if err != nil {
		t.Fatal(err)
	}
	userResolved, err := ResolvePath(userRoot)
	if err != nil {
		t.Fatal(err)
	}
	configured, conflict, err := inspectPiConfiguredDiscovery(userRoot, userResolved, source, view)
	if err != nil || conflict != nil {
		t.Fatalf("configured discovery %+v %v", conflict, err)
	}
	relative, err := filepath.Rel(statePath, view)
	if err != nil {
		t.Fatal(err)
	}
	relative = filepath.ToSlash(relative)
	var entries []state.OwnedEntry
	for _, path := range []string{"pi-filtered", filepath.ToSlash(filepath.Dir(relative)), relative, relative + "/skill"} {
		observation, err := ObserveDestination(root, path, false)
		if err != nil || !observation.Exists {
			t.Fatalf("observe %s: %v", path, err)
		}
		entries = append(entries, observation.Object)
	}
	dir := entries[2]
	index := 0
	entries = append(entries, state.OwnedEntry{Destination: filepath.Join(targetRoot, "settings.json"), Kind: "settings-entry", Identity: settingsObserved.Object.Identity, ContentSHA256: settingsObserved.Object.ContentSHA256, EntryIndex: &index, EntryValue: view})
	manifest := &state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "next", LastTransaction: "fixture-txn", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: source, Identity: "fixture-source"}}, Entries: entries}
	op := state.JournalOperation{ID: "dir", Destination: view, Action: "create", Kind: "directory", Precondition: state.JournalPrecondition{Kind: "absent"}, Desired: "directory", StageName: ".harness-sync-stage-" + strings.Repeat("a", 32), StagedIdentity: dir.Identity, StageEvidenceRecorded: true, CompletionRecorded: true}
	input := ApprovalInput{Source: "opencode", SourceRoot: source, SourceRootIdentity: "fixture-source", ManifestGeneration: "previous", Inventory: []Entry{{Path: ".", Value: "fixture-tree"}}, PiSkillView: &PiSkillView{Mode: "filtered", Path: view, SourcePath: source, TargetRoot: targetRoot, TargetRootIdentity: piIdentity, StateRoot: statePath, StateRootIdentity: stateIdentity, SharedSkillRoot: shared, SharedRootResolved: sharedResolved, SharedRootIdentity: "absent", SharedRootSnapshot: "absent", ConfiguredEntriesInspected: true, ConfiguredDiscovery: []PiConfiguredDiscovery{configured}, SettingsPath: filepath.Join(targetRoot, "settings.json"), SettingsBefore: "absent", SettingsAfter: settingsObserved.Object.ContentSHA256, Portable: []string{"skill"}, Excluded: []PiExcludedSkill{{Name: "browser", Reason: "excluded"}}}}
	planID, err := ApprovalID(input)
	if err != nil {
		t.Fatal(err)
	}
	journal := state.Journal{Version: 1, Transaction: "fixture-txn", PlanID: planID, ManifestGeneration: "previous", Operations: []state.JournalOperation{op}}
	observed, err := ObserveRecoveryOwnedDirectory(root, relative, manifest)
	if err != nil || !observed.DirectoryOwnedContentsVerified {
		t.Fatalf("owned observation %+v: %v", observed, err)
	}
	decision, err := EvaluateRecovery(journal, op, observed, nil, manifest, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("ownership without approved selection accepted: %s %v", decision, err)
	}
	observed, err = ObservePiFilteredRecoveryView(root, relative, manifest, input)
	if err != nil || !observed.DirectoryOwnedContentsVerified {
		t.Fatalf("filtered observation %+v: %v", observed, err)
	}
	decision, err = EvaluateRecovery(journal, op, observed, nil, manifest, true, true)
	if err != nil || decision != RecoveryFinalize {
		t.Fatalf("finalize %s: %v", decision, err)
	}
	changedInput := input
	changedView := *input.PiSkillView
	changedView.Portable = nil
	changedInput.PiSkillView = &changedView
	if _, err := ObservePiFilteredRecoveryView(root, relative, manifest, changedInput); err == nil {
		t.Fatal("owned but unreviewed skill accepted")
	}
	if err := os.WriteFile(userFile, []byte("user change"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ObservePiFilteredRecoveryView(root, relative, manifest, input); err == nil || !strings.Contains(err.Error(), "configured Pi discovery changed") {
		t.Fatalf("changed configured root accepted: %v", err)
	}
	if err := os.WriteFile(userFile, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	settingsPath := filepath.Join(targetRoot, "settings.json")
	if err := os.WriteFile(settingsPath, []byte(`{"skills":[],"theme":"user-change"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ObservePiFilteredRecoveryView(root, relative, manifest, input); err == nil {
		t.Fatal("changed Pi settings accepted")
	}
	if err := os.WriteFile(settingsPath, settings, 0600); err != nil {
		t.Fatal(err)
	}
	changedManifest := *manifest
	changedManifest.Entries = append(append([]state.OwnedEntry{}, manifest.Entries...), state.OwnedEntry{Destination: filepath.Join(base, "other"), Kind: "file", Identity: "other", ContentSHA256: strings.Repeat("c", 64)})
	decision, err = EvaluateRecovery(journal, op, observed, nil, &changedManifest, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("changed manifest %s: %v", decision, err)
	}
	if err := os.WriteFile(filepath.Join(view, "foreign"), []byte("user"), 0600); err != nil {
		t.Fatal(err)
	}
	observed, err = ObservePiFilteredRecoveryView(root, relative, manifest, input)
	if err != nil || observed.DirectoryOwnedContentsVerified {
		t.Fatalf("foreign content accepted %+v: %v", observed, err)
	}
	decision, err = EvaluateRecovery(journal, op, observed, nil, manifest, true, true)
	if err != nil || decision != RecoveryConflict {
		t.Fatalf("foreign content %s: %v", decision, err)
	}
	if _, err := os.Stat(filepath.Join(view, "foreign")); err != nil {
		t.Fatalf("foreign content modified: %v", err)
	}
	if err := os.MkdirAll(shared, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := ObservePiFilteredRecoveryView(root, relative, manifest, input); err == nil {
		t.Fatal("changed shared discovery precondition accepted")
	}
	if err := os.Rename(targetRoot, filepath.Join(base, "old-pi")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(targetRoot, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := ObservePiFilteredRecoveryView(root, relative, manifest, input); err == nil || !strings.Contains(err.Error(), "Pi target root identity") {
		t.Fatalf("replaced Pi target root accepted: %v", err)
	}
}
