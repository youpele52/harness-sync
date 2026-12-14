package plan

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPiSharedDiscoveryAbsentAndSymlinkAreDistinguished(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	source := filepath.Join(home, "source")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	evidence, conflict := piSharedRootExposure(source, filepath.Join(home, "pi"), filepath.Join(home, "state", "view"))
	if conflict != nil || evidence.Status != "absent" || evidence.Identity != "absent" || evidence.ResolvedPath == "" {
		t.Fatalf("absent %+v %+v", evidence, conflict)
	}
	if err := os.MkdirAll(filepath.Join(home, ".agents"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(source, filepath.Join(home, ".agents", "skills")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	evidence, conflict = piSharedRootExposure(source, filepath.Join(home, "pi"), filepath.Join(home, "state", "view"))
	if conflict == nil || evidence.Status != "unknown" {
		t.Fatalf("source alias accepted: %+v %+v", evidence, conflict)
	}
}

func TestPiSharedDiscoveryExposureIsNotHiddenByFilteredView(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	shared := filepath.Join(home, ".agents", "skills")
	if err := os.MkdirAll(shared, 0700); err != nil {
		t.Fatal(err)
	}
	piRoot := filepath.Join(home, "pi")
	evidence, conflict := piSharedRootExposure(shared, piRoot, filepath.Join(home, "state", "view"))
	if conflict == nil || conflict.Destination != shared || evidence.Path != shared {
		t.Fatalf("shared discovery bypass not blocked: %+v %+v", evidence, conflict)
	}
	unrelated := filepath.Join(home, "other-source", "skills")
	if err := os.MkdirAll(unrelated, 0700); err != nil {
		t.Fatal(err)
	}
	evidence, conflict = piSharedRootExposure(unrelated, piRoot, filepath.Join(home, "state", "view"))
	if conflict != nil || evidence.Status != "present" || evidence.Identity == "" || len(evidence.SnapshotSHA256) != 64 {
		t.Fatalf("unrelated source blocked: %+v %+v", evidence, conflict)
	}
}
