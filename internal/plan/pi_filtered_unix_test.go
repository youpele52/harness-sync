//go:build darwin || linux

package plan

import (
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/state"
)

func TestPiFilteredViewRequiresOwnedDirectoriesAndSafePrune(t *testing.T) {
	base := t.TempDir()
	statePath, source := filepath.Join(base, "state"), filepath.Join(base, "source", "skills")
	piRoot := filepath.Join(base, "pi")
	view := PiFilteredViewPath(statePath, piRoot)
	for _, dir := range []string{view, filepath.Join(source, "portable"), filepath.Join(source, "browser")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"portable", "browser"} {
		if err := os.Symlink(filepath.Join(source, name), filepath.Join(view, name)); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	root, err := os.OpenRoot(statePath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	record := func(relative string) state.OwnedEntry {
		t.Helper()
		observed, err := ObserveDestination(root, relative, false)
		if err != nil || !observed.Exists {
			t.Fatalf("observe %s: %v", relative, err)
		}
		return observed.Object
	}
	viewRelative, err := filepath.Rel(statePath, view)
	if err != nil {
		t.Fatal(err)
	}
	viewRelative = filepath.ToSlash(viewRelative)
	manifest := &state.Manifest{Entries: []state.OwnedEntry{record("pi-filtered"), record(filepath.ToSlash(filepath.Dir(viewRelative))), record(viewRelative), record(viewRelative + "/portable"), record(viewRelative + "/browser")}}
	withoutPrune, err := inspectPiFilteredView(statePath, piRoot, root, manifest, source, []string{"portable"}, []string{"browser"}, false, false)
	if err != nil || !withoutPrune.Intents.Blocked || len(withoutPrune.Intents.Stale) != 1 || len(withoutPrune.Intents.Operations) != 0 {
		t.Fatalf("no prune %+v: %v", withoutPrune, err)
	}
	preserved, err := inspectPiFilteredView(statePath, piRoot, root, manifest, source, []string{"portable"}, []string{"browser"}, false, true)
	if err != nil || !preserved.Intents.Blocked || len(preserved.Intents.Stale) != 0 || len(preserved.Intents.Operations) != 0 {
		t.Fatalf("unverified source %+v: %v", preserved, err)
	}
	if _, err := inspectPiFilteredView(statePath, piRoot, root, manifest, source, []string{"portable"}, []string{"browser"}, true, true); err == nil {
		t.Fatal("unverified source prune accepted")
	}
	withPrune, err := inspectPiFilteredView(statePath, piRoot, root, manifest, source, []string{"portable"}, []string{"browser"}, true, false)
	if err != nil || withPrune.Intents.Blocked || len(withPrune.Intents.Operations) != 1 || withPrune.Intents.Operations[0].Action != "remove" || !withPrune.Intents.Operations[0].RequiresReviewedPlan || withPrune.Intents.Operations[0].Destination != filepath.Join(view, "browser") {
		t.Fatalf("prune %+v: %v", withPrune, err)
	}
	newSource := filepath.Join(base, "new-source", "skills")
	if err := os.MkdirAll(filepath.Join(newSource, "portable"), 0700); err != nil {
		t.Fatal(err)
	}
	switched, err := inspectPiFilteredView(statePath, piRoot, root, manifest, newSource, []string{"portable"}, []string{"browser"}, true, false)
	if err != nil || switched.Intents.Blocked || len(switched.Intents.Operations) != 2 {
		t.Fatalf("switch %+v: %v", switched, err)
	}
	foundUpdate := false
	for _, operation := range switched.Intents.Operations {
		if operation.Action == "update" && operation.RequiresReviewedPlan && operation.Precondition.Identity != "" {
			foundUpdate = true
		}
	}
	if !foundUpdate {
		t.Fatalf("reviewable owned retarget missing: %+v", switched)
	}
	if operations, err := switched.Intents.ReadyOperations(); err == nil || len(operations) != 0 {
		t.Fatal("retarget bypassed reviewed-plan gate")
	}
	if err := os.Rename(filepath.Join(view, "browser"), filepath.Join(base, "old-browser-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(source, "browser"), filepath.Join(view, "browser")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	replaced, err := inspectPiFilteredView(statePath, piRoot, root, manifest, source, []string{"portable"}, []string{"browser"}, true, false)
	if err != nil || !replaced.Intents.Blocked {
		t.Fatalf("replacement %+v: %v", replaced, err)
	}
	if err := os.WriteFile(filepath.Join(view, "foreign"), []byte("user"), 0600); err != nil {
		t.Fatal(err)
	}
	foreign, err := inspectPiFilteredView(statePath, piRoot, root, manifest, source, []string{"portable"}, []string{"browser"}, true, false)
	if err != nil || !foreign.Intents.Blocked {
		t.Fatalf("foreign %+v: %v", foreign, err)
	}
	data, err := os.ReadFile(filepath.Join(view, "foreign"))
	if err != nil || string(data) != "user" {
		t.Fatalf("foreign file changed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(view, "browser")); err != nil {
		t.Fatalf("stale link removed: %v", err)
	}
}

func TestPiFilteredViewDoesNotAdoptMatchingLink(t *testing.T) {
	base := t.TempDir()
	statePath, source := filepath.Join(base, "state"), filepath.Join(base, "source", "skills")
	piRoot := filepath.Join(base, "pi")
	view := PiFilteredViewPath(statePath, piRoot)
	if err := os.MkdirAll(view, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "portable"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(source, "portable"), filepath.Join(view, "portable")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(statePath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	parent, err := ObserveDestination(root, "pi-filtered", false)
	if err != nil {
		t.Fatal(err)
	}
	viewRelative, err := filepath.Rel(statePath, view)
	if err != nil {
		t.Fatal(err)
	}
	viewRelative = filepath.ToSlash(viewRelative)
	partition, err := ObserveDestination(root, filepath.ToSlash(filepath.Dir(viewRelative)), false)
	if err != nil {
		t.Fatal(err)
	}
	directory, err := ObserveDestination(root, viewRelative, false)
	if err != nil {
		t.Fatal(err)
	}
	manifest := &state.Manifest{Entries: []state.OwnedEntry{parent.Object, partition.Object, directory.Object}}
	result, err := inspectPiFilteredView(statePath, piRoot, root, manifest, source, []string{"portable"}, []string{"browser"}, false, false)
	if err != nil || !result.Intents.Blocked || len(result.Intents.Conflicts) != 1 {
		t.Fatalf("unowned match %+v: %v", result, err)
	}
}

func TestPiFilteredViewReportsSymlinkParentAsConflict(t *testing.T) {
	base := t.TempDir()
	statePath, source, piRoot := filepath.Join(base, "state"), filepath.Join(base, "source", "skills"), filepath.Join(base, "pi")
	if err := os.Mkdir(statePath, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "portable"), 0700); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(base, "foreign")
	if err := os.Mkdir(foreign, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(foreign, filepath.Join(statePath, "pi-filtered")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(statePath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	view, err := inspectPiFilteredView(statePath, piRoot, root, nil, source, []string{"portable"}, []string{"browser"}, false, false)
	if err != nil || !view.Intents.Blocked || len(view.Intents.Conflicts) != 1 || len(view.Intents.Operations) != 0 {
		t.Fatalf("symlink parent %+v: %v", view, err)
	}
	if target, err := os.Readlink(filepath.Join(statePath, "pi-filtered")); err != nil || target != foreign {
		t.Fatalf("foreign link changed: %s %v", target, err)
	}
}

func TestPiFilteredViewRejectsUnownedDirectory(t *testing.T) {
	base := t.TempDir()
	statePath, source := filepath.Join(base, "state"), filepath.Join(base, "source", "skills")
	piRoot := filepath.Join(base, "pi")
	if err := os.MkdirAll(PiFilteredViewPath(statePath, piRoot), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(source, "portable"), 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(statePath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	view, err := inspectPiFilteredView(statePath, piRoot, root, nil, source, []string{"portable"}, []string{"browser"}, true, false)
	if err != nil || !view.Intents.Blocked || len(view.Intents.Conflicts) < 1 {
		t.Fatalf("unowned view %+v: %v", view, err)
	}
}
