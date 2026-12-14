//go:build darwin

package securefs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// These tests characterize an isolated name-based candidate, not a production
// publication primitive. A 0700 directory does not exclude same-UID writers.
func TestExclusiveRenameRejectsExistingDestinationFixture(t *testing.T) {
	base := t.TempDir()
	stageDir, destDir := filepath.Join(base, "stage"), filepath.Join(base, "target")
	for _, dir := range []string{stageDir, destDir} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(stageDir, "object"), []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(destDir, "output"), []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	src, err := os.Open(stageDir)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.Open(destDir)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	err = unix.RenameatxNp(int(src.Fd()), "object", int(dst.Fd()), "output", unix.RENAME_EXCL)
	if !errors.Is(err, unix.EEXIST) {
		t.Fatalf("expected existing destination conflict, got %v", err)
	}
	for path, want := range map[string]string{filepath.Join(stageDir, "object"): "owned", filepath.Join(destDir, "output"): "foreign"} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("fixture object changed: %s %q %v", path, data, err)
		}
	}
}

func TestPinnedDestinationCanBeMovedBeforeRenameFixture(t *testing.T) {
	base := t.TempDir()
	source, target := filepath.Join(base, "stage"), filepath.Join(base, "target")
	for _, dir := range []string{source, target} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "object"), []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	src, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	moved := filepath.Join(base, "moved-target")
	if err := os.Rename(target, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := unix.RenameatxNp(int(src.Fd()), "object", int(dst.Fd()), "output", unix.RENAME_EXCL); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(target, "output")); !os.IsNotExist(err) {
		t.Fatalf("unexpected output in replacement target: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(moved, "output")); err != nil || string(data) != "owned" {
		t.Fatalf("pinned directory was not moved: %q %v", data, err)
	}
}

func TestProtectedStageDoesNotRevokeExistingWriterFixture(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "stage")
	if err := os.WriteFile(path, []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	writer, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.WriteAt([]byte("other"), 0); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "other" {
		t.Fatalf("existing writer was unexpectedly revoked: %q %v", data, err)
	}
}

func TestProtectedStageDoesNotPreventSameUserReplacementFixture(t *testing.T) {
	base := t.TempDir()
	stageDir, destDir := filepath.Join(base, "stage"), filepath.Join(base, "target")
	for _, dir := range []string{stageDir, destDir} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	stage := filepath.Join(stageDir, "object")
	if err := os.WriteFile(stage, []byte("owned"), 0600); err != nil {
		t.Fatal(err)
	}
	pinned, err := os.Open(stage)
	if err != nil {
		t.Fatal(err)
	}
	defer pinned.Close()
	src, err := os.Open(stageDir)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	dst, err := os.Open(destDir)
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	if err := os.Rename(stage, filepath.Join(stageDir, "original")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stage, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := unix.RenameatxNp(int(src.Fd()), "object", int(dst.Fd()), "output", unix.RENAME_EXCL); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(destDir, "output"))
	if err != nil || string(data) != "foreign" {
		t.Fatalf("fixture did not reproduce replacement: %q %v", data, err)
	}
	original, err := pinned.Stat()
	if err != nil {
		t.Fatal(err)
	}
	installed, err := os.Lstat(filepath.Join(destDir, "output"))
	if err != nil || os.SameFile(original, installed) {
		t.Fatalf("replacement identity not distinguished: %v", err)
	}
}
