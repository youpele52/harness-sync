package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadPreferenceDoesNotCreateState(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	preference, err := ReadPreference(dir)
	if err != nil || preference.Source != "opencode" {
		t.Fatalf("preference %+v: %v", preference, err)
	}
	if _, err := os.Lstat(dir); !os.IsNotExist(err) {
		t.Fatalf("state created: %v", err)
	}
}

func TestReadPreferenceRejectsDanglingParentAlias(t *testing.T) {
	root := t.TempDir()
	alias := filepath.Join(root, "alias")
	if err := os.Symlink(filepath.Join(root, "missing"), alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := ReadPreference(filepath.Join(alias, "state")); err == nil {
		t.Fatal("dangling parent silently treated as absent state")
	}
}

func TestReadPreferenceRejectsMalformedAndLinkedFiles(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "preference.json")
	if err := os.WriteFile(file, []byte(`{"version":1,"source":"pi"}`), 0600); err != nil {
		t.Fatal(err)
	}
	preference, err := ReadPreference(dir)
	if err != nil || preference.Source != "pi" {
		t.Fatalf("preference %+v: %v", preference, err)
	}
	if err := os.WriteFile(file, []byte(`{"version":1,"source":"unknown"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadPreference(dir); err == nil {
		t.Fatal("invalid preference accepted")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "missing"), file); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := ReadPreference(dir); err == nil {
		t.Fatal("preference symlink accepted")
	}
}
