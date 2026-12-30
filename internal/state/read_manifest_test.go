package state

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/securefs"
)

// privateDir is a state folder as hs makes it. On Windows an administrator's
// ordinary folders and files belong to a group, which hs rejects.
func privateDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "state")
	if err := securefs.MkdirPrivate(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writePrivate(t *testing.T, path string, data []byte) {
	t.Helper()
	f, err := securefs.CreatePrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestReadManifestIsReadOnlyAndRejectsForeignState(t *testing.T) {
	dir := privateDir(t)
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
	writePrivate(t, file, data)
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
	dir := privateDir(t)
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
