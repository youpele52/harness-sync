//go:build windows

package securefs

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsObjectIdentityRequiresVolumeAndFileID(t *testing.T) {
	info := windows.ByHandleFileInformation{VolumeSerialNumber: 1, FileIndexLow: 2}
	if !sameWindowsObject(info, info) {
		t.Fatal("valid identity rejected")
	}
	other := info
	other.FileIndexLow = 3
	if sameWindowsObject(info, other) {
		t.Fatal("foreign identity accepted")
	}
	info.VolumeSerialNumber = 0
	if sameWindowsObject(info, info) {
		t.Fatal("unavailable identity accepted")
	}
}

func TestWindowsObserveFileAndMissing(t *testing.T) {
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
	if err != nil || observed.Kind != "file" || observed.Inode == 0 || observed.Identity == "" || observed.ContentSHA256 != fmt.Sprintf("%x", want) {
		t.Fatalf("file %+v: %v", observed, err)
	}
}

func TestWindowsObserveTreatsSymlinkAsReparse(t *testing.T) {
	dir := t.TempDir()
	foreign := filepath.Join(t.TempDir(), "foreign")
	if err := os.WriteFile(foreign, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(foreign, filepath.Join(dir, "link")); err != nil {
		t.Skipf("symlink privilege unavailable: %v", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	parent, err := OpenParentNoFollow(root, "link")
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	observed, err := parent.Observe()
	if err != nil || observed.Kind != "reparse" || observed.ContentSHA256 != "" {
		t.Fatalf("observation %+v: %v", observed, err)
	}
}
