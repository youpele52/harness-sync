//go:build darwin || linux

package securefs

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStageNewFileIsExclusiveAndLeavesEvidence(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	parent, err := OpenParentNoFollow(root, "destination")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	name, err := NewStageName()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parent.StageNewFile(nil, name, []byte("fixture")); err == nil {
		t.Fatal("stage without durable journal permit accepted")
	}
	if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
		t.Fatalf("stage created without permit: %v", err)
	}
	// Synthetic permit is available only to this package's fixture tests.
	want := sha256.Sum256([]byte("fixture"))
	permit := &StagePermit{journalDurable: true, transaction: "fixture-txn", planID: strings.Repeat("a", 64), destination: filepath.Join(dir, "destination"), stageName: name, contentSHA256: fmt.Sprintf("%x", want)}
	if _, err := parent.StageNewFile(permit, name, []byte("different")); err == nil {
		t.Fatal("permit accepted different content")
	}
	stage, err := parent.StageNewFile(permit, name, []byte("fixture"))
	if err != nil {
		t.Fatal(err)
	}
	evidence := stage.Evidence()
	if evidence.Name != name || evidence.Identity == "" || evidence.ContentSHA256 != fmt.Sprintf("%x", want) {
		t.Fatalf("evidence %+v", evidence)
	}
	foreignHash := sha256.Sum256([]byte("foreign"))
	foreignPermit := &StagePermit{journalDurable: true, transaction: "fixture-txn", planID: strings.Repeat("a", 64), destination: filepath.Join(dir, "destination"), stageName: name, contentSHA256: fmt.Sprintf("%x", foreignHash)}
	if other, err := parent.StageNewFile(foreignPermit, name, []byte("foreign")); err == nil {
		other.Close()
		t.Fatal("existing stage replaced")
	}
	if err := stage.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || string(data) != "fixture" {
		t.Fatalf("stage content %q: %v", data, err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "destination")); !os.IsNotExist(err) {
		t.Fatalf("destination unexpectedly exists: %v", err)
	}
}

func TestStageNewFileRejectsUnsafeNames(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	parent, err := OpenParentNoFollow(root, "destination")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	empty := sha256.Sum256(nil)
	for _, name := range []string{"../escape", "destination", ".harness-sync-stage-INVALID"} {
		permit := &StagePermit{journalDurable: true, transaction: "fixture-txn", planID: strings.Repeat("a", 64), destination: filepath.Join(root.Name(), "destination"), stageName: name, contentSHA256: fmt.Sprintf("%x", empty)}
		if stage, err := parent.StageNewFile(permit, name, nil); err == nil {
			stage.Close()
			t.Fatalf("accepted %q", name)
		}
	}
}
