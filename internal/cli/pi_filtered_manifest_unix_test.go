//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

func snapshotFilteredFixture(t *testing.T, root string) map[string]string {
	t.Helper()
	result := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			result[path] = "directory"
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			result[path] = "link:" + target
			return err
		}
		data, err := os.ReadFile(path)
		result[path] = "file:" + string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func TestPiFilteredManifestPruneIsExplicitAndReadOnly(t *testing.T) {
	base := t.TempDir()
	source, statePath, piRoot := filepath.Join(base, "source"), filepath.Join(base, "state"), filepath.Join(base, "pi")
	view := plan.PiFilteredViewPath(statePath, piRoot)
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "skills", "browser"), filepath.Join(source, "agents"), view, piRoot} {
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
	for _, name := range []string{"portable", "browser"} {
		if err := os.Symlink(filepath.Join(source, "skills", name), filepath.Join(view, name)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	root, err := os.OpenRoot(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var entries []state.OwnedEntry
	viewRelative, err := filepath.Rel(statePath, view)
	if err != nil {
		root.Close()
		t.Fatal(err)
	}
	viewRelative = filepath.ToSlash(viewRelative)
	for _, path := range []string{"pi-filtered", filepath.ToSlash(filepath.Dir(viewRelative)), viewRelative, viewRelative + "/portable", viewRelative + "/browser"} {
		observation, err := plan.ObserveDestination(root, path, false)
		if err != nil || !observation.Exists {
			root.Close()
			t.Fatalf("observe %s: %v", path, err)
		}
		entries = append(entries, observation.Object)
	}
	root.Close()
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "fixture", LastTransaction: "fixture-txn", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: source, Identity: "fixture-source"}}, Entries: entries}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(statePath, "manifest.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshotFilteredFixture(t, base)
	args := []string{"--dry-run", "--source-root", source, "--state-dir", statePath, "--inspect-target", "pi", "--target-root", piRoot, "--report"}
	for _, prune := range []bool{false, true} {
		invocation := append([]string{}, args...)
		if prune {
			invocation = append(invocation, "--prune")
		}
		var out, stderr bytes.Buffer
		expected := 3
		if prune {
			expected = 0
		}
		if code := Run(invocation, &out, &stderr); code != expected {
			t.Fatalf("prune %v: exit %d: %s %s", prune, code, &out, &stderr)
		}
		var report preview
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		inspection := report.TargetInspection
		if inspection == nil || inspection.ReadyForApply || inspection.PiFilteredView == nil || len(inspection.PiFilteredView.DirectoryRecordMatches) != 3 || len(inspection.PiFilteredView.Intents.Stale) != 1 {
			t.Fatalf("inspection %+v", inspection)
		}
		if prune && (inspection.Intents.Blocked || len(inspection.PiFilteredView.Intents.Operations) != 1 || inspection.PiFilteredView.Intents.Operations[0].Action != "remove") {
			t.Fatalf("prune %+v", inspection)
		}
		if !prune && !inspection.Intents.Blocked {
			t.Fatalf("stale exposure was not blocked: %+v", inspection)
		}
	}
	if !reflect.DeepEqual(snapshotFilteredFixture(t, base), before) {
		t.Fatal("inspection modified fixture")
	}
}
