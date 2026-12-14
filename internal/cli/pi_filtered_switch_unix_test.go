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

func TestPiFilteredSourceSwitchPreviewsOwnedRetargetWithoutWrites(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("USERPROFILE", base)
	oldSource, newSource := filepath.Join(base, "old"), filepath.Join(base, "new")
	statePath, piRoot := filepath.Join(base, "state"), filepath.Join(base, "pi")
	view := plan.PiFilteredViewPath(statePath, piRoot)
	for _, dir := range []string{filepath.Join(oldSource, "skills", "portable"), filepath.Join(newSource, "skills", "portable"), filepath.Join(newSource, "skills", "browser"), filepath.Join(newSource, "agents"), view, piRoot} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for file, content := range map[string]string{
		filepath.Join(oldSource, "skills", "portable", "SKILL.md"): "old bytes\n",
		filepath.Join(newSource, "opencode.json"):                  `{}`,
		filepath.Join(newSource, "skills", "portable", "SKILL.md"): "---\ndescription: Portable\n---\nnew bytes\n",
		filepath.Join(newSource, "skills", "browser", "SKILL.md"):  "---\ndescription: Browser\n---\nbrowser_click\n",
	} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(oldSource, "skills", "portable"), filepath.Join(view, "portable")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	settingsPath := filepath.Join(piRoot, "settings.json")
	settings, err := json.Marshal(map[string]any{"skills": []string{view}, "theme": "dark"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, settings, 0600); err != nil {
		t.Fatal(err)
	}
	stateRoot, err := os.OpenRoot(statePath)
	if err != nil {
		t.Fatal(err)
	}
	viewRelative, err := filepath.Rel(statePath, view)
	if err != nil {
		t.Fatal(err)
	}
	viewRelative = filepath.ToSlash(viewRelative)
	var records []state.OwnedEntry
	for _, relative := range []string{"pi-filtered", filepath.ToSlash(filepath.Dir(viewRelative)), viewRelative, viewRelative + "/portable"} {
		observed, err := plan.ObserveDestination(stateRoot, relative, false)
		if err != nil || !observed.Exists {
			stateRoot.Close()
			t.Fatalf("observe %s: %v", relative, err)
		}
		records = append(records, observed.Object)
	}
	stateRoot.Close()
	pi, err := os.OpenRoot(piRoot)
	if err != nil {
		t.Fatal(err)
	}
	settingsObserved, err := plan.ObserveDestination(pi, "settings.json", false)
	pi.Close()
	if err != nil {
		t.Fatal(err)
	}
	index := 0
	records = append(records, state.OwnedEntry{Destination: settingsPath, Kind: "settings-entry", Identity: settingsObserved.Object.Identity, ContentSHA256: settingsObserved.Object.ContentSHA256, EntryIndex: &index, EntryValue: view})
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "previous", LastTransaction: "fixture", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: oldSource, Identity: "old-source"}}, Entries: records}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(statePath, "manifest.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshotFilteredFixture(t, base)
	args := []string{"--dry-run", "--source-root", newSource, "--state-dir", statePath, "--inspect-target", "pi", "--target-root", piRoot, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	inspection := report.TargetInspection
	if inspection == nil || inspection.ReadyForApply || inspection.Intents.Blocked || inspection.SourceTransition == nil || !inspection.SourceTransition.RequiresReviewedPlan || inspection.PiSettings == nil || inspection.PiSettings.Action != "unchanged" || inspection.PiFilteredView == nil || len(inspection.PiFilteredView.Intents.Operations) != 1 {
		t.Fatalf("switch %+v", inspection)
	}
	op := inspection.PiFilteredView.Intents.Operations[0]
	if op.Action != "update" || !op.RequiresReviewedPlan || op.Value != filepath.Join(newSource, "skills", "portable") || op.Precondition.Target != filepath.Join(oldSource, "skills", "portable") {
		t.Fatalf("retarget %+v", op)
	}
	if operations, err := inspection.Intents.ReadyOperations(); err == nil || len(operations) != 0 {
		t.Fatal("source switch bypassed review")
	}
	if !reflect.DeepEqual(snapshotFilteredFixture(t, base), before) {
		t.Fatal("source-switch preview changed fixture")
	}
}
