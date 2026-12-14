//go:build darwin || linux

package plan

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestApprovalIDChangesWhenSameContentSourceRootIsReplaced(t *testing.T) {
	base := t.TempDir()
	source := filepath.Join(base, "source")
	create := func() {
		t.Helper()
		if err := os.Mkdir(source, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(source, "file"), []byte("same content"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	create()
	firstSnapshot, firstIdentity, err := SnapshotSourceWithIdentity(source)
	if err != nil {
		t.Fatal(err)
	}
	input := ApprovalInput{Source: "opencode", SourceRoot: source, SourceRootIdentity: firstIdentity, Inventory: firstSnapshot, ManifestGeneration: "absent"}
	firstID, err := ApprovalID(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(source, filepath.Join(base, "old")); err != nil {
		t.Fatal(err)
	}
	create()
	secondSnapshot, secondIdentity, err := SnapshotSourceWithIdentity(source)
	if err != nil || !reflect.DeepEqual(firstSnapshot, secondSnapshot) {
		t.Fatalf("fixture content differs: %v", err)
	}
	input.SourceRootIdentity = secondIdentity
	input.Inventory = secondSnapshot
	secondID, err := ApprovalID(input)
	if err != nil || firstID == secondID {
		t.Fatalf("replacement was not bound to fingerprint: %v", err)
	}
}
