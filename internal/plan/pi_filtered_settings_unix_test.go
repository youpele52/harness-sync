//go:build darwin || linux

package plan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/state"
)

func TestPiOwnedCanonicalEntryReplacementDoesNotHideUnownedDuplicate(t *testing.T) {
	base := t.TempDir()
	piRoot, source := filepath.Join(base, "pi"), filepath.Join(base, "source", "skills")
	view := PiFilteredViewPath(filepath.Join(base, "state"), piRoot)
	if err := os.Mkdir(piRoot, 0700); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"skills": []string{source, source}})
	if err != nil {
		t.Fatal(err)
	}
	settingsPath := filepath.Join(piRoot, "settings.json")
	if err := os.WriteFile(settingsPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(piRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	observed, err := ObserveDestination(root, "settings.json", false)
	if err != nil {
		t.Fatal(err)
	}
	index := 0
	owner := state.OwnedEntry{Destination: settingsPath, Kind: "settings-entry", Identity: observed.Object.Identity, ContentSHA256: observed.Object.ContentSHA256, EntryIndex: &index, EntryValue: source}
	inspection, _, conflict, err := inspectPiSettings(root, &state.Manifest{Entries: []state.OwnedEntry{owner}}, view, []string{"portable"})
	if err != nil || conflict != nil || inspection.Action != "replace" || !inspection.RequiresReviewedPlan {
		t.Fatalf("replacement %+v: %v", inspection, err)
	}
	conflict, err = inspectPiExposure(root, source, view, []string{"portable"}, &inspection)
	if err != nil || conflict == nil {
		t.Fatalf("unowned duplicate was not blocked: %v", err)
	}
	data, err = json.Marshal(map[string]any{"skills": []string{source}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, data, 0600); err != nil {
		t.Fatal(err)
	}
	inspection, _, conflict, err = inspectPiSettings(root, &state.Manifest{Entries: []state.OwnedEntry{owner}}, view, []string{"portable"})
	if err != nil || conflict != nil || inspection.Action != "replace" || !inspection.RequiresReviewedPlan {
		t.Fatalf("owned transition %+v: %v", inspection, err)
	}
	conflict, err = inspectPiExposure(root, source, view, []string{"portable"}, &inspection)
	if err != nil || conflict != nil || !inspection.ConfiguredEntriesInspected {
		t.Fatalf("reviewable owned replacement blocked: %+v %v", conflict, err)
	}
}

func TestPiFilteredExposureDoesNotTrustUnownedExistingView(t *testing.T) {
	base := t.TempDir()
	piRoot, source := filepath.Join(base, "pi"), filepath.Join(base, "source", "skills")
	view := PiFilteredViewPath(filepath.Join(base, "state"), piRoot)
	if err := os.Mkdir(piRoot, 0700); err != nil {
		t.Fatal(err)
	}
	settings, err := json.Marshal(map[string]any{"skills": []string{view}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(piRoot, "settings.json"), settings, 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(piRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	inspection, _, settingsConflict, err := inspectPiSettings(root, nil, view, nil)
	if err != nil || settingsConflict != nil {
		t.Fatalf("settings %+v: %v", inspection, err)
	}
	conflict, err := inspectPiExposure(root, source, view, nil, &inspection)
	if err != nil || conflict == nil {
		t.Fatalf("unowned view exposure accepted: %v", err)
	}
}
