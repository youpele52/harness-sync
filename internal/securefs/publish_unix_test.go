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

func fixtureStage(t *testing.T, dir string) (*os.Root, *PinnedParent, *StagedFile, *PublicationPermit) {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	parent, err := OpenParentNoFollow(root, "output")
	if err != nil {
		root.Close()
		t.Fatal(err)
	}
	name, err := NewStageName()
	if err != nil {
		parent.Close()
		root.Close()
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("fixture"))
	stagePermit := &StagePermit{journalDurable: true, transaction: "fixture-txn", planID: strings.Repeat("a", 64), destination: filepath.Join(dir, "output"), stageName: name, contentSHA256: fmt.Sprintf("%x", digest)}
	stage, err := parent.StageNewFile(stagePermit, name, []byte("fixture"))
	if err != nil {
		parent.Close()
		root.Close()
		t.Fatal(err)
	}
	evidence := stage.Evidence()
	permit := &PublicationPermit{journalDurable: true, transaction: evidence.Transaction, planID: evidence.PlanID, destination: filepath.Join(dir, "output"), stageName: evidence.Name, identity: evidence.Identity, contentSHA256: evidence.ContentSHA256}
	return root, parent, stage, permit
}

func TestProductionUnixPublicationRemainsDisabled(t *testing.T) {
	dir := t.TempDir()
	root, parent, stage, permit := fixtureStage(t, dir)
	defer root.Close()
	defer parent.Close()
	defer stage.Close()
	if err := stage.PublishNewFile(permit); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("unsafe publication was enabled: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "output")); !os.IsNotExist(err) {
		t.Fatalf("destination created: %v", err)
	}
}

func TestPublishNewFileRequiresExactDurableEvidence(t *testing.T) {
	dir := t.TempDir()
	root, parent, stage, permit := fixtureStage(t, dir)
	defer root.Close()
	defer parent.Close()
	defer stage.Close()
	if err := stage.publishNewFileFixture(nil); err == nil {
		t.Fatal("publication without evidence accepted")
	}
	wrong := *permit
	wrong.planID = strings.Repeat("b", 64)
	if err := stage.publishNewFileFixture(&wrong); err == nil {
		t.Fatal("stale plan permit accepted")
	}
	wrong = *permit
	wrong.identity = "foreign"
	if err := stage.publishNewFileFixture(&wrong); err == nil {
		t.Fatal("incorrect identity accepted")
	}
	if err := stage.publishNewFileFixture(permit); err != nil {
		t.Fatal(err)
	}
	installed, err := os.Stat(filepath.Join(dir, "output"))
	if err != nil {
		t.Fatal(err)
	}
	staged, err := os.Stat(filepath.Join(dir, stage.Evidence().Name))
	if err != nil || !os.SameFile(installed, staged) {
		t.Fatalf("installed object is not staged object: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "output"))
	if err != nil || string(data) != "fixture" {
		t.Fatalf("content %q: %v", data, err)
	}
}

func TestPublishRejectsSameContentForeignStageReplacement(t *testing.T) {
	dir := t.TempDir()
	root, parent, stage, permit := fixtureStage(t, dir)
	defer root.Close()
	defer parent.Close()
	defer stage.Close()
	stagePath := filepath.Join(dir, stage.Evidence().Name)
	if err := os.Rename(stagePath, filepath.Join(dir, "old-stage")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stagePath, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := stage.publishNewFileFixture(permit); err == nil {
		t.Fatal("foreign stage replacement accepted")
	}
	data, err := os.ReadFile(stagePath)
	if err != nil || string(data) != "fixture" {
		t.Fatalf("foreign stage changed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "output")); !os.IsNotExist(err) {
		t.Fatalf("destination created: %v", err)
	}
}

func TestPublishNewFileNeverOverwritesForeignDestination(t *testing.T) {
	dir := t.TempDir()
	root, parent, stage, permit := fixtureStage(t, dir)
	defer root.Close()
	defer parent.Close()
	defer stage.Close()
	foreign := filepath.Join(dir, "output")
	if err := os.WriteFile(foreign, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := stage.publishNewFileFixture(permit); err == nil {
		t.Fatal("foreign destination replaced")
	}
	data, err := os.ReadFile(foreign)
	if err != nil || string(data) != "foreign" {
		t.Fatalf("foreign content changed: %v", err)
	}
}
