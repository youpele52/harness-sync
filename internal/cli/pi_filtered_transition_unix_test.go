//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

func TestPiOwnedCanonicalEntryHasReviewableFilteredTransition(t *testing.T) {
	base := t.TempDir()
	source, statePath, piRoot := filepath.Join(base, "source"), filepath.Join(base, "state"), filepath.Join(base, "pi")
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "skills", "browser"), filepath.Join(source, "agents"), statePath, piRoot} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for file, content := range map[string]string{
		filepath.Join(source, "opencode.json"):                  `{}`,
		filepath.Join(source, "skills", "portable", "SKILL.md"): "---\ndescription: Portable\n---\nBody\n",
		filepath.Join(source, "skills", "browser", "SKILL.md"):  "---\ndescription: Browser\n---\nbrowser_click\n",
	} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	settingsPath := filepath.Join(piRoot, "settings.json")
	settings, err := json.Marshal(map[string]any{"skills": []string{filepath.Join(source, "skills")}, "theme": "dark"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, settings, 0600); err != nil {
		t.Fatal(err)
	}
	pi, err := os.OpenRoot(piRoot)
	if err != nil {
		t.Fatal(err)
	}
	observed, err := plan.ObserveDestination(pi, "settings.json", false)
	pi.Close()
	if err != nil {
		t.Fatal(err)
	}
	index := 0
	owned := state.OwnedEntry{Destination: settingsPath, Kind: "settings-entry", Identity: observed.Object.Identity, ContentSHA256: observed.Object.ContentSHA256, EntryIndex: &index, EntryValue: filepath.Join(source, "skills")}
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "previous", LastTransaction: "fixture", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: source, Identity: "fixture-source"}}, Entries: []state.OwnedEntry{owned}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(statePath, "manifest.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source-root", source, "--state-dir", statePath, "--inspect-target", "pi", "--target-root", piRoot, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	inspection := report.TargetInspection
	if inspection == nil || inspection.ReadyForApply || inspection.Intents.Blocked || inspection.PiSettings == nil || inspection.PiSettings.Action != "replace" || !inspection.PiSettings.RequiresReviewedPlan || !inspection.PiSettings.OwnershipRecordMatches || inspection.PiSettings.After != plan.PiFilteredViewPath(statePath, piRoot) {
		t.Fatalf("transition %+v", inspection)
	}
	if operations, err := inspection.Intents.ReadyOperations(); err == nil || len(operations) != 0 {
		t.Fatal("reviewable transition released operations without authorization")
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("preview modified fixture")
	}
}
