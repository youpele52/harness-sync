//go:build darwin || linux

package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReadManifestRejectsGroupWritableRecord(t *testing.T) {
	dir := t.TempDir()
	manifest := Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "fixture", LastTransaction: "fixture-transaction", LastAppliedSource: "opencode", LastAppliedRoots: []SourceRoot{{Path: filepath.Join(dir, "source"), Identity: "fixture-source"}}, Entries: []OwnedEntry{}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(file, 0660); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := ReadManifest(root); err == nil {
		t.Fatal("group-writable manifest accepted")
	}
}
