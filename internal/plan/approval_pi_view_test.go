package plan

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestApprovalIDBindsPiFilteredViewAndExclusions(t *testing.T) {
	root := t.TempDir()
	stateRoot, targetRoot := filepath.Join(root, "state"), filepath.Join(root, "pi")
	view := PiSkillView{Mode: "filtered", Path: PiFilteredViewPath(stateRoot, targetRoot), SourcePath: filepath.Join(root, "source", "skills"), TargetRoot: targetRoot, TargetRootIdentity: "pi-root", StateRoot: stateRoot, StateRootIdentity: "state-root", SharedSkillRoot: filepath.Join(root, "home", ".agents", "skills"), SharedRootResolved: filepath.Join(root, "home", ".agents", "skills"), SharedRootIdentity: "absent", SharedRootSnapshot: "absent", ConfiguredEntriesInspected: true, SettingsPath: filepath.Join(targetRoot, "settings.json"), SettingsBefore: "absent", SettingsAfter: strings.Repeat("a", 64), Portable: []string{"zeta", "alpha"}, Excluded: []PiExcludedSkill{{Name: "browser", Reason: "unsupported tool"}}}
	base := ApprovalInput{Source: "opencode", SourceRoot: filepath.Join(root, "source"), SourceRootIdentity: "fixture", ManifestGeneration: "absent", Inventory: []Entry{{Path: ".", Value: "fixture-tree"}}, PiSkillView: &view}
	id, err := ApprovalID(base)
	if err != nil {
		t.Fatal(err)
	}
	reordered := view
	reordered.Portable = []string{"alpha", "zeta"}
	base.PiSkillView = &reordered
	again, err := ApprovalID(base)
	if err != nil || id != again || view.Portable[0] != "zeta" {
		t.Fatalf("ordering or input mutation: %v", err)
	}
	changed := reordered
	changed.Excluded = []PiExcludedSkill{{Name: "browser", Reason: "different reason"}}
	base.PiSkillView = &changed
	if next, err := ApprovalID(base); err != nil || next == id {
		t.Fatalf("exclusion reason not bound: %v", err)
	}
	changed = reordered
	changed.TargetRoot = filepath.Join(root, "other-pi")
	changed.SettingsPath = filepath.Join(changed.TargetRoot, "settings.json")
	changed.Path = PiFilteredViewPath(stateRoot, changed.TargetRoot)
	base.PiSkillView = &changed
	if next, err := ApprovalID(base); err != nil || next == id {
		t.Fatalf("target-specific view not bound: %v", err)
	}
	changed.Path = filepath.Join(root, "other-view")
	base.PiSkillView = &changed
	if _, err := ApprovalID(base); err == nil {
		t.Fatal("view outside target partition accepted")
	}
	changed = reordered
	changed.Uninspected = []PiSourceIssue{{Path: "skills/unknown", Reason: "definition missing"}}
	base.PiSkillView = &changed
	if next, err := ApprovalID(base); err != nil || next == id {
		t.Fatalf("uninspected skill not bound: %v", err)
	}
	changed = reordered
	changed.Uninspected = []PiSourceIssue{{Path: "skills/alpha/SKILL.md", Reason: "unknown supporting file"}}
	base.PiSkillView = &changed
	if _, err := ApprovalID(base); err == nil {
		t.Fatal("portable and uninspected skill overlap accepted")
	}
	changed = reordered
	changed.SharedSkillRoot = filepath.Join(root, "other-home", ".agents", "skills")
	base.PiSkillView = &changed
	if next, err := ApprovalID(base); err != nil || next == id {
		t.Fatalf("Pi shared discovery path not bound: %v", err)
	}
	changed = reordered
	changed.ConfiguredDiscovery = []PiConfiguredDiscovery{{Path: filepath.Join(root, "user-skills"), ResolvedPath: filepath.Join(root, "user-skills"), Status: "directory", Identity: "user-root", SnapshotSHA256: strings.Repeat("f", 64), Evidence: "direct fixture inspection"}}
	base.PiSkillView = &changed
	withConfigured, err := ApprovalID(base)
	if err != nil || withConfigured == id {
		t.Fatalf("configured discovery not bound: %v", err)
	}
	changed.ConfiguredDiscovery[0].SnapshotSHA256 = strings.Repeat("1", 64)
	base.PiSkillView = &changed
	if next, err := ApprovalID(base); err != nil || next == withConfigured {
		t.Fatalf("configured snapshot change not bound: %v", err)
	}
	changed = reordered
	changed.SharedRootResolved = filepath.Join(root, "other-resolved", "skills")
	base.PiSkillView = &changed
	if next, err := ApprovalID(base); err != nil || next == id {
		t.Fatalf("Pi shared discovery alias not bound: %v", err)
	}
	changed = reordered
	changed.SharedRootIdentity = "replacement-shared-root"
	changed.SharedRootSnapshot = strings.Repeat("d", 64)
	base.PiSkillView = &changed
	if next, err := ApprovalID(base); err != nil || next == id {
		t.Fatalf("Pi shared discovery identity not bound: %v", err)
	}
	changedSnapshot := changed
	changedSnapshot.SharedRootSnapshot = strings.Repeat("e", 64)
	base.PiSkillView = &changedSnapshot
	first, err := ApprovalID(base)
	if err != nil || first == id {
		t.Fatalf("Pi shared snapshot not bound: %v", err)
	}
	base.PiSkillView = &changed
	second, err := ApprovalID(base)
	if err != nil || first == second {
		t.Fatalf("Pi shared snapshot change not bound: %v", err)
	}
	changed = reordered
	changed.SharedSkillRoot = changed.SourcePath
	changed.SharedRootResolved = changed.SourcePath
	base.PiSkillView = &changed
	if _, err := ApprovalID(base); err == nil {
		t.Fatal("shared discovery bypass accepted")
	}
	changed = reordered
	changed.SharedRootIdentity = "unknown"
	base.PiSkillView = &changed
	if _, err := ApprovalID(base); err == nil {
		t.Fatal("unverified shared discovery identity accepted")
	}
	changed = reordered
	changed.TargetRootIdentity = "replacement-pi-root"
	base.PiSkillView = &changed
	if next, err := ApprovalID(base); err != nil || next == id {
		t.Fatalf("Pi target identity not bound: %v", err)
	}
	changed = reordered
	changed.StateRootIdentity = "replacement-state-root"
	base.PiSkillView = &changed
	if next, err := ApprovalID(base); err != nil || next == id {
		t.Fatalf("Pi state identity not bound: %v", err)
	}
	changed = reordered
	changed.SettingsAfter = "absent"
	base.PiSkillView = &changed
	if _, err := ApprovalID(base); err == nil {
		t.Fatal("portable skills without settings result accepted")
	}
	changed = reordered
	changed.SettingsAfter = strings.Repeat("b", 64)
	base.PiSkillView = &changed
	if next, err := ApprovalID(base); err != nil || next == id {
		t.Fatalf("Pi settings result not bound: %v", err)
	}
	changed = reordered
	changed.SettingsBefore = strings.Repeat("c", 64)
	base.PiSkillView = &changed
	if _, err := ApprovalID(base); err == nil {
		t.Fatal("settings hash without identity accepted")
	}
	index := 0
	changed.SettingsIdentity, changed.OwnedIndex, changed.OwnedValue = "settings-id", &index, "old-source"
	base.PiSkillView = &changed
	ownedID, err := ApprovalID(base)
	if err != nil || ownedID == id {
		t.Fatalf("owned settings slot not bound: %v", err)
	}
	index = 1
	newID, err := ApprovalID(base)
	if err != nil || newID == ownedID {
		t.Fatalf("settings slot change not bound: %v", err)
	}
	changed = reordered
	changed.Mode = "canonical"
	base.PiSkillView = &changed
	if _, err := ApprovalID(base); err == nil {
		t.Fatal("canonical view with exclusions accepted")
	}
	changed = reordered
	changed.Portable = []string{"browser"}
	base.PiSkillView = &changed
	if _, err := ApprovalID(base); err == nil {
		t.Fatal("overlapping skill classifications accepted")
	}
	changed = reordered
	changed.SourcePath = filepath.Join(root, "unrelated", "skills")
	base.PiSkillView = &changed
	if _, err := ApprovalID(base); err == nil {
		t.Fatal("unfingerprinted Pi source accepted")
	}
	base.PiSkillView = &reordered
	base.Inventory = nil
	if _, err := ApprovalID(base); err == nil {
		t.Fatal("missing Pi source inventory accepted")
	}
}
