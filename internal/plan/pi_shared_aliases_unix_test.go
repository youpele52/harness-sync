//go:build darwin || linux

package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPiSharedDiscoverySnapshotChangesAndRejectsSourceAlias(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	shared, source, piRoot := filepath.Join(home, ".agents", "skills"), filepath.Join(home, "source", "skills"), filepath.Join(home, "pi")
	view := PiFilteredViewPath(filepath.Join(home, "state"), piRoot)
	for _, dir := range []string{shared, filepath.Join(source, "browser")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	before, conflict := piSharedRootExposure(source, piRoot, view)
	if conflict != nil || len(before.SnapshotSHA256) != 64 {
		t.Fatalf("before %+v %+v", before, conflict)
	}
	if err := os.WriteFile(filepath.Join(shared, "unrelated.md"), []byte("user"), 0600); err != nil {
		t.Fatal(err)
	}
	after, conflict := piSharedRootExposure(source, piRoot, view)
	if conflict != nil || before.SnapshotSHA256 == after.SnapshotSHA256 {
		t.Fatalf("shared change not bound: %+v %+v", after, conflict)
	}
	if err := os.Rename(filepath.Join(shared, "unrelated.md"), filepath.Join(home, "old-unrelated")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shared, "unrelated.md"), []byte("user"), 0600); err != nil {
		t.Fatal(err)
	}
	replaced, conflict := piSharedRootExposure(source, piRoot, view)
	if conflict != nil || replaced.SnapshotSHA256 == after.SnapshotSHA256 {
		t.Fatalf("same-content replacement not bound: %+v %+v", replaced, conflict)
	}
	if err := os.Symlink(filepath.Join(source, "browser"), filepath.Join(shared, "alias")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, conflict = piSharedRootExposure(source, piRoot, view)
	if conflict == nil || !strings.Contains(conflict.Reason, "may expose") {
		t.Fatalf("source alias accepted: %+v", conflict)
	}
}

func TestPiSharedDiscoveryBindsDirectSkillContent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	shared, source, piRoot := filepath.Join(home, ".agents", "skills"), filepath.Join(home, "source", "skills"), filepath.Join(home, "pi")
	for _, dir := range []string{filepath.Join(shared, "user-skill"), source} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(shared, "user-skill", "SKILL.md")
	if err := os.WriteFile(file, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	view := PiFilteredViewPath(filepath.Join(home, "state"), piRoot)
	before, conflict := piSharedRootExposure(source, piRoot, view)
	if conflict != nil {
		t.Fatal(conflict.Reason)
	}
	if err := os.WriteFile(file, []byte("second"), 0600); err != nil {
		t.Fatal(err)
	}
	after, conflict := piSharedRootExposure(source, piRoot, view)
	if conflict != nil || before.SnapshotSHA256 == after.SnapshotSHA256 {
		t.Fatalf("skill content change not bound: %+v %+v", after, conflict)
	}
}

func TestPiSharedDiscoveryRejectsDuplicateFilteredViewAlias(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	shared, source, piRoot := filepath.Join(home, ".agents", "skills"), filepath.Join(home, "source", "skills"), filepath.Join(home, "pi")
	view := PiFilteredViewPath(filepath.Join(home, "state"), piRoot)
	for _, dir := range []string{shared, source, view} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(view, filepath.Join(shared, "duplicate")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, conflict := piSharedRootExposure(source, piRoot, view)
	if conflict == nil || !strings.Contains(conflict.Reason, "duplicate the filtered view") {
		t.Fatalf("duplicate alias accepted: %+v", conflict)
	}
}

func TestPiSharedDiscoveryRejectsUnverifiedHardLinkedDefinition(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	shared, source, piRoot := filepath.Join(home, ".agents", "skills"), filepath.Join(home, "source", "skills"), filepath.Join(home, "pi")
	for _, dir := range []string{filepath.Join(shared, "user-skill"), filepath.Join(source, "browser")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	original := filepath.Join(source, "browser", "SKILL.md")
	if err := os.WriteFile(original, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(original, filepath.Join(shared, "user-skill", "SKILL.md")); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	_, conflict := piSharedRootExposure(source, piRoot, PiFilteredViewPath(filepath.Join(home, "state"), piRoot))
	if conflict == nil || !strings.Contains(conflict.Reason, "hard-link") {
		t.Fatalf("hardlinked definition accepted: %+v", conflict)
	}
}

func TestPiSharedDiscoveryRejectsNestedDefinitionAlias(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	shared, source, piRoot := filepath.Join(home, ".agents", "skills"), filepath.Join(home, "source", "skills"), filepath.Join(home, "pi")
	for _, dir := range []string{filepath.Join(shared, "user-skill"), filepath.Join(source, "browser")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "browser", "SKILL.md"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(source, "browser", "SKILL.md"), filepath.Join(shared, "user-skill", "SKILL.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	_, conflict := piSharedRootExposure(source, piRoot, PiFilteredViewPath(filepath.Join(home, "state"), piRoot))
	if conflict == nil || !strings.Contains(conflict.Reason, "may expose") {
		t.Fatalf("definition alias accepted: %+v", conflict)
	}
}
