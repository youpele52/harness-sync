//go:build darwin || linux

package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/state"
)

func TestPiOwnedSettingsPreserveUnrelatedEditsAndRejectDrift(t *testing.T) {
	base := t.TempDir()
	rootPath := filepath.Join(base, "pi")
	if err := os.Mkdir(rootPath, 0700); err != nil {
		t.Fatal(err)
	}
	sourceSkills := filepath.Join(base, "source", "skills")
	settingsPath := filepath.Join(rootPath, "settings.json")
	write := func(entry, theme string) {
		t.Helper()
		text := fmt.Sprintf(`{"skills":["user-before",%q,"user-after"],"theme":%q}`, entry, theme)
		if err := os.WriteFile(settingsPath, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(sourceSkills, "one")
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	observed, err := ObserveDestination(root, "settings.json", false)
	if err != nil {
		t.Fatal(err)
	}
	index := 1
	entry := state.OwnedEntry{Destination: settingsPath, Kind: "settings-entry", Identity: observed.Object.Identity, ContentSHA256: observed.Object.ContentSHA256, EntryIndex: &index, EntryValue: sourceSkills}
	manifest := &state.Manifest{Entries: []state.OwnedEntry{entry}}
	write(sourceSkills, "two")
	result, _, conflict, err := inspectPiSettings(root, manifest, sourceSkills, []string{"example"})
	if err != nil || conflict != nil || result.Action != "unchanged" || len(result.UntouchedEntries) != 2 {
		t.Fatalf("settings %+v conflict %+v: %v", result, conflict, err)
	}
	result, _, conflict, err = inspectPiSettings(root, manifest, filepath.Join(base, "new-source", "skills"), []string{"example"})
	if err != nil || conflict != nil || result.Action != "replace" || !result.RequiresReviewedPlan || !result.OwnershipRecordMatches || result.OwnedIndex == nil || *result.OwnedIndex != 1 || !strings.Contains(result.Reason, "reviewed plan") {
		t.Fatalf("switch %+v conflict %+v: %v", result, conflict, err)
	}
	write("independently-changed", "two")
	result, _, conflict, err = inspectPiSettings(root, manifest, sourceSkills, []string{"example"})
	if err != nil || conflict == nil || result.Action != "conflict" {
		t.Fatalf("drift %+v conflict %+v: %v", result, conflict, err)
	}
}

func TestPiHomeAliasIsNotDuplicatedOrAdopted(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	rootPath := filepath.Join(home, "pi")
	if err := os.Mkdir(rootPath, 0700); err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(rootPath, "settings.json")
	original := `{"skills":["~/.config/opencode/skills"]}`
	if err := os.WriteFile(settings, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	result, _, conflict, err := inspectPiSettings(root, nil, filepath.Join(home, ".config", "opencode", "skills"), []string{"example"})
	if err != nil || conflict != nil || result.Action != "unchanged" || !result.ExistingEquivalent || result.Before != "~/.config/opencode/skills" {
		t.Fatalf("settings %+v conflict %+v: %v", result, conflict, err)
	}
	observed, err := ObserveDestination(root, "settings.json", false)
	if err != nil {
		t.Fatal(err)
	}
	index := 0
	owner := state.OwnedEntry{Destination: settings, Kind: "settings-entry", Identity: observed.Object.Identity, ContentSHA256: observed.Object.ContentSHA256, EntryIndex: &index, EntryValue: "~/.config/opencode/skills"}
	result, _, conflict, err = inspectPiSettings(root, &state.Manifest{Entries: []state.OwnedEntry{owner}}, filepath.Join(home, ".config", "opencode", "skills"), []string{"example"})
	if err != nil || conflict != nil || result.Action != "unchanged" || result.ExistingEquivalent {
		t.Fatalf("owned settings %+v conflict %+v: %v", result, conflict, err)
	}
	after, err := os.ReadFile(settings)
	if err != nil || string(after) != original {
		t.Fatalf("settings changed: %v", err)
	}
}

func TestPiRelativeSkillEntryFailsClosed(t *testing.T) {
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "settings.json"), []byte(`{"skills":["relative-entry"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	result, _, conflict, err := inspectPiSettings(root, nil, filepath.Join(base, "source", "skills"), []string{"example"})
	if err != nil || conflict == nil || result.Action != "conflict" || !strings.Contains(result.Reason, "equivalence is unverified") {
		t.Fatalf("settings %+v conflict %+v: %v", result, conflict, err)
	}
}

func TestPiUnownedEquivalentIsNotAdopted(t *testing.T) {
	base := t.TempDir()
	rootPath := filepath.Join(base, "pi")
	if err := os.Mkdir(rootPath, 0700); err != nil {
		t.Fatal(err)
	}
	sourceSkills := filepath.Join(base, "source", "skills")
	if err := os.WriteFile(filepath.Join(rootPath, "settings.json"), []byte(fmt.Sprintf(`{"skills":[%q]}`, sourceSkills)), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	result, _, conflict, err := inspectPiSettings(root, nil, sourceSkills, []string{"example"})
	if err != nil || conflict != nil || result.Action != "unchanged" || !result.ExistingEquivalent || !strings.Contains(result.Reason, "not adopted") {
		t.Fatalf("settings %+v conflict %+v: %v", result, conflict, err)
	}
}

func TestPiOwnedSettingsAcceptOnlyANewDeviceNumber(t *testing.T) {
	base := t.TempDir()
	skills, settings := filepath.Join(base, "source", "skills"), filepath.Join(base, "settings.json")
	if err := os.WriteFile(settings, []byte(fmt.Sprintf(`{"skills":[%q]}`, skills)), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	observed, err := ObserveDestination(root, "settings.json", false)
	if err != nil {
		t.Fatal(err)
	}
	for field, want := range map[int]string{1: "unchanged", 3: "conflict"} {
		parts := strings.Split(observed.Object.Identity, ":")
		parts[field] += "0"
		index := 0
		entry := state.OwnedEntry{Destination: settings, Kind: "settings-entry", Identity: strings.Join(parts, ":"), ContentSHA256: observed.Object.ContentSHA256, EntryIndex: &index, EntryValue: skills}
		result, _, _, err := inspectPiSettings(root, &state.Manifest{Entries: []state.OwnedEntry{entry}}, skills, []string{"example"})
		if err != nil || result.Action != want {
			t.Errorf("field %d: %+v %v", field, result, err)
		}
	}
}
