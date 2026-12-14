//go:build darwin || linux

package securefs

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// This fixture documents why name-based link publication is not sufficient
// for production authorization even when an identity check immediately precedes it.
func TestNameBasedPublicationCanLinkReplacementAfterCheck(t *testing.T) {
	dir := t.TempDir()
	root, parent, stage, _ := fixtureStage(t, dir)
	defer root.Close()
	defer parent.Close()
	defer stage.Close()
	if err := stage.verifyStage(); err != nil {
		t.Fatal(err)
	}
	stagePath := filepath.Join(dir, stage.Evidence().Name)
	if err := os.Rename(stagePath, filepath.Join(dir, "original-stage")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stagePath, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	parentFD := int(parent.directories[len(parent.directories)-1].Fd())
	if err := unix.Linkat(parentFD, stage.Evidence().Name, parentFD, parent.leaf, 0); err != nil {
		t.Fatal(err)
	}
	installed, err := os.ReadFile(filepath.Join(dir, "output"))
	if err != nil || string(installed) != "foreign" {
		t.Fatalf("fixture did not reproduce name race: %q %v", installed, err)
	}
	if err := stage.verifyPublished(); err == nil {
		t.Fatal("post-check failed to detect foreign replacement")
	}
}
