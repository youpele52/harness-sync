//go:build darwin || linux

package plan

import (
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/state"
)

func TestPiFilteredPruneNeverTouchesAnotherTargetView(t *testing.T) {
	base := t.TempDir()
	statePath, source := filepath.Join(base, "state"), filepath.Join(base, "source", "skills")
	firstRoot, secondRoot := filepath.Join(base, "pi-one"), filepath.Join(base, "pi-two")
	firstView, secondView := PiFilteredViewPath(statePath, firstRoot), PiFilteredViewPath(statePath, secondRoot)
	for _, dir := range []string{firstView, secondView, filepath.Join(source, "browser")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, view := range []string{firstView, secondView} {
		if err := os.Symlink(filepath.Join(source, "browser"), filepath.Join(view, "browser")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
	}
	root, err := os.OpenRoot(statePath)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var records []state.OwnedEntry
	paths := []string{filepath.Join(statePath, "pi-filtered"), filepath.Dir(firstView), firstView, filepath.Join(firstView, "browser"), filepath.Dir(secondView), secondView, filepath.Join(secondView, "browser")}
	for _, path := range paths {
		relative, err := filepath.Rel(statePath, path)
		if err != nil {
			t.Fatal(err)
		}
		observation, err := ObserveDestination(root, filepath.ToSlash(relative), false)
		if err != nil || !observation.Exists {
			t.Fatalf("observe %s: %v", path, err)
		}
		records = append(records, observation.Object)
	}
	view, err := inspectPiFilteredView(statePath, firstRoot, root, &state.Manifest{Entries: records}, source, nil, []string{"browser"}, true, false)
	if err != nil || view.Intents.Blocked || len(view.Intents.Operations) != 1 || view.Intents.Operations[0].Destination != filepath.Join(firstView, "browser") {
		t.Fatalf("first view %+v: %v", view, err)
	}
	if target, err := os.Readlink(filepath.Join(secondView, "browser")); err != nil || target != filepath.Join(source, "browser") {
		t.Fatalf("other view changed: %s %v", target, err)
	}
}
