//go:build linux

package securefs

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

func fixtureAnonymousStage(t *testing.T, dir string) (*os.Root, *PinnedParent, *AnonymousStagedFile, *PublicationPermit) {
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
	stagePermit := &StagePermit{journalDurable: true, transaction: "fixture", planID: strings.Repeat("a", 64), destination: filepath.Join(dir, "output"), stageName: name, contentSHA256: fmt.Sprintf("%x", digest)}
	stage, err := parent.StageAnonymousNewFile(stagePermit, []byte("fixture"))
	if err != nil {
		parent.Close()
		root.Close()
		if errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EINVAL) || errors.Is(err, unix.ENOSYS) || strings.Contains(err.Error(), "identity unavailable") {
			t.Skipf("unnamed staging unavailable: %v", err)
		}
		t.Fatal(err)
	}
	evidence := stage.Evidence()
	permit := &PublicationPermit{journalDurable: true, transaction: evidence.Transaction, planID: evidence.PlanID, destination: filepath.Join(dir, "output"), stageName: evidence.Name, identity: evidence.Identity, contentSHA256: evidence.ContentSHA256}
	return root, parent, stage, permit
}

func TestAnonymousCreateLinuxRequiresEvidenceAndPreservesForeign(t *testing.T) {
	dir := t.TempDir()
	root, parent, stage, permit := fixtureAnonymousStage(t, dir)
	defer root.Close()
	defer parent.Close()
	defer stage.Close()
	if _, err := os.Lstat(filepath.Join(dir, stage.Evidence().Name)); !os.IsNotExist(err) {
		t.Fatalf("unexpected named stage: %v", err)
	}
	if err := stage.PublishNewFile(nil); err == nil {
		t.Fatal("missing evidence accepted")
	}
	foreign := filepath.Join(dir, "output")
	if err := os.WriteFile(foreign, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	publicationErr := stage.PublishNewFile(permit)
	if data, err := os.ReadFile(foreign); err != nil || string(data) != "foreign" {
		t.Fatalf("foreign output changed: %v", err)
	}
	if errors.Is(publicationErr, unix.EPERM) || errors.Is(publicationErr, unix.ENOENT) || errors.Is(publicationErr, unix.EOPNOTSUPP) {
		t.Skipf("descriptor publication unavailable: %v", publicationErr)
	}
	if !errors.Is(publicationErr, unix.EEXIST) {
		t.Fatalf("foreign output did not conflict: %v", publicationErr)
	}
}

func TestAnonymousCreateLinuxRejectsOccupiedLogicalStage(t *testing.T) {
	dir := t.TempDir()
	root, parent, stage, permit := fixtureAnonymousStage(t, dir)
	defer root.Close()
	defer parent.Close()
	defer stage.Close()
	foreign := filepath.Join(dir, stage.Evidence().Name)
	if err := os.WriteFile(foreign, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := stage.PublishNewFile(permit); err == nil {
		t.Fatal("occupied logical stage accepted")
	}
	if data, err := os.ReadFile(foreign); err != nil || string(data) != "foreign" {
		t.Fatalf("foreign stage changed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(dir, "output")); !os.IsNotExist(err) {
		t.Fatalf("output created despite stage conflict: %v", err)
	}
}

func TestAnonymousCreateLinuxPublishesExactStagedIdentity(t *testing.T) {
	dir := t.TempDir()
	root, parent, stage, permit := fixtureAnonymousStage(t, dir)
	defer root.Close()
	defer parent.Close()
	defer stage.Close()
	if err := stage.PublishNewFile(permit); err != nil {
		if errors.Is(err, unix.EPERM) || errors.Is(err, unix.ENOENT) || errors.Is(err, unix.EOPNOTSUPP) {
			t.Skipf("descriptor publication unavailable: %v", err)
		}
		t.Fatal(err)
	}
	actual, err := parent.ObserveBounded(7)
	if err != nil || actual.Kind != "file" || actual.Identity != stage.Evidence().Identity || actual.ContentSHA256 != stage.Evidence().ContentSHA256 {
		t.Fatalf("published %+v: %v", actual, err)
	}
	if data, err := os.ReadFile(filepath.Join(dir, "output")); err != nil || string(data) != "fixture" {
		t.Fatalf("published %q: %v", data, err)
	}
}
