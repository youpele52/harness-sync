//go:build darwin || linux

package securefs

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

func TestObserveDoesNotFollowLeafSymlink(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "target"), 0700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "foreign")
	if err := os.WriteFile(outside, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "target", "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	parent, err := OpenParentNoFollow(root, "target/link")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	observed, err := parent.Observe()
	if err != nil || observed.Kind != "link" || observed.LinkTarget != outside || observed.ContentSHA256 != "" {
		t.Fatalf("observation %+v: %v", observed, err)
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "foreign" {
		t.Fatalf("foreign file changed: %v", err)
	}
}

func TestObservationRejectsSameInodeMetadataDrift(t *testing.T) {
	original := unix.Stat_t{Dev: 1, Ino: 2, Mode: unix.S_IFREG, Size: 7}
	changed := original
	changed.Ctim.Nsec++
	if sameUnixObject(original, changed) {
		t.Fatal("metadata drift accepted")
	}
	changed = original
	changed.Size++
	if sameUnixObject(original, changed) {
		t.Fatal("size drift accepted")
	}
}

func TestObserveFileAndAbsence(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	parent, err := OpenParentNoFollow(root, "file")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	absent, err := parent.Observe()
	if err != nil || absent.Kind != "absent" {
		t.Fatalf("absent %+v: %v", absent, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	observed, err := parent.Observe()
	want := sha256.Sum256([]byte("fixture"))
	if err != nil || observed.Kind != "file" || observed.ContentSHA256 != fmt.Sprintf("%x", want) || observed.Inode == 0 || observed.Identity == "" {
		t.Fatalf("file %+v: %v", observed, err)
	}
}
