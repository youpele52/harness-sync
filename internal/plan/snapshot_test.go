package plan

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSnapshotBindsSupportingFilesAndDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "skill"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "empty"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "skill", "asset.txt")
	if err := os.WriteFile(file, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	first, err := SnapshotSource(root)
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := SnapshotSource(root)
	if err != nil || !reflect.DeepEqual(first, repeated) {
		t.Fatalf("not deterministic: %v %v", repeated, err)
	}
	if len(first) != 4 {
		t.Fatalf("entries: %+v", first)
	}
	if err := os.WriteFile(file, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	changed, err := SnapshotSource(root)
	if err != nil || reflect.DeepEqual(first, changed) {
		t.Fatalf("content change not observed: %v %v", changed, err)
	}
	base := ApprovalInput{Source: "opencode", SourceRoot: root, SourceRootIdentity: "fixture-root", ManifestGeneration: "absent", Inventory: first}
	id, err := ApprovalID(base)
	if err != nil {
		t.Fatal(err)
	}
	base.Inventory = changed
	other, err := ApprovalID(base)
	if err != nil || other == id {
		t.Fatalf("approval did not change: %v", err)
	}
}

func TestSnapshotRejectsEmptySourceRoot(t *testing.T) {
	if _, err := SnapshotSource(""); err == nil {
		t.Fatal("empty source root accepted")
	}
}

func TestSnapshotRejectsManagedLinks(t *testing.T) {
	root := t.TempDir()
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := SnapshotSource(root); err == nil {
		t.Fatal("source symlink accepted")
	}
}
