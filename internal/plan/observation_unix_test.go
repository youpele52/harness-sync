//go:build darwin || linux

package plan

import (
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/state"
)

func TestObservedForeignFileIsNotAdopted(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "agents"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "agents", "review.md")
	if err := os.WriteFile(file, []byte("same content"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	observed, err := ObserveDestination(root, "agents/review.md", false)
	if err != nil {
		t.Fatal(err)
	}
	desired := []DesiredOutput{{Destination: file, Kind: "file", Value: observed.Object.ContentSHA256}}
	observations := map[string]ObservedOutput{file: observed}
	preview, err := BuildIntents(desired, nil, observations, false, false)
	if err != nil || !preview.Blocked || len(preview.Conflicts) != 1 {
		t.Fatalf("unowned %+v: %v", preview, err)
	}
	// This synthetic record stands in for independently verified manifest data.
	record := observed.Object
	preview, err = BuildIntents(desired, []state.OwnedEntry{record}, observations, false, false)
	if err != nil || preview.Blocked || len(preview.Unchanged) != 1 {
		t.Fatalf("owned %+v: %v", preview, err)
	}
	if err := os.WriteFile(file, []byte("modified"), 0600); err != nil {
		t.Fatal(err)
	}
	changed, err := ObserveDestination(root, "agents/review.md", false)
	if err != nil {
		t.Fatal(err)
	}
	preview, err = BuildIntents(desired, []state.OwnedEntry{record}, map[string]ObservedOutput{file: changed}, false, false)
	if err != nil || !preview.Blocked {
		t.Fatalf("drift %+v: %v", preview, err)
	}
}

func TestObservedLinkTargetIsNormalizedWithoutFollowing(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "agents"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../source", filepath.Join(dir, "agents", "review")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	observed, err := ObserveDestination(root, "agents/review", false)
	if err != nil || !observed.Exists || observed.Object.Kind != "link" || observed.Object.Target != filepath.Join(dir, "source") {
		t.Fatalf("observed %+v: %v", observed, err)
	}
}
