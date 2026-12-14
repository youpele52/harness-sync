package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestReadManifestIsReadOnlyAndRejectsForeignState(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	manifest, err := ReadManifest(root)
	if err != nil || manifest != nil {
		t.Fatalf("absent manifest %+v: %v", manifest, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("absent read created state: %v %v", entries, err)
	}
	valid := Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "fixture", LastTransaction: "fixture-transaction", LastAppliedSource: "opencode", LastAppliedRoots: []SourceRoot{{Path: filepath.Join(dir, "source"), Identity: "fixture-source"}}, Entries: []OwnedEntry{}}
	data, err := json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "manifest.json")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	manifest, err = ReadManifest(root)
	if err != nil || manifest == nil || manifest.Generation != "fixture" {
		t.Fatalf("manifest %+v: %v", manifest, err)
	}
	valid.ManagedBy = "foreign"
	data, err = json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadManifest(root); err == nil {
		t.Fatal("foreign manifest accepted")
	}
}

func TestReadManifestRejectsSymlink(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "foreign")
	if err := os.WriteFile(outside, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "manifest.json")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, err := ReadManifest(root); err == nil {
		t.Fatal("manifest symlink accepted")
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "foreign" {
		t.Fatalf("foreign content changed: %v", err)
	}
}
