//go:build darwin || linux

package plan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfiguredPiSkillRootCannotHideSourceAlias(t *testing.T) {
	base := t.TempDir()
	piRoot, sourceSkills, otherRoot := filepath.Join(base, "pi"), filepath.Join(base, "source", "skills"), filepath.Join(base, "other")
	for _, dir := range []string{piRoot, filepath.Join(sourceSkills, "browser"), filepath.Join(otherRoot, "user-skill")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(sourceSkills, "browser", "SKILL.md"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(otherRoot, "user-skill", "SKILL.md")
	if err := os.Symlink(filepath.Join(sourceSkills, "browser", "SKILL.md"), alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	data, err := json.Marshal(map[string]any{"skills": []string{otherRoot}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(piRoot, "settings.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(piRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	view := PiFilteredViewPath(filepath.Join(base, "state"), piRoot)
	settings, _, conflict, err := inspectPiSettings(root, nil, view, []string{"portable"})
	if err != nil || conflict != nil {
		t.Fatalf("settings %+v: %v", settings, err)
	}
	conflict, err = inspectPiExposure(root, sourceSkills, view, []string{"portable"}, &settings)
	if err != nil || conflict == nil || !strings.Contains(conflict.Reason, "may expose") || settings.ConfiguredEntriesInspected {
		t.Fatalf("alias accepted: %+v %+v %v", settings, conflict, err)
	}
	if target, err := os.Readlink(alias); err != nil || target != filepath.Join(sourceSkills, "browser", "SKILL.md") {
		t.Fatalf("user alias changed: %s %v", target, err)
	}
}

func TestConfiguredPiSkillRootSnapshotChangesWithContent(t *testing.T) {
	base := t.TempDir()
	sourceSkills, otherRoot := filepath.Join(base, "source", "skills"), filepath.Join(base, "other")
	for _, dir := range []string{sourceSkills, filepath.Join(otherRoot, "user-skill")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(otherRoot, "user-skill", "SKILL.md")
	if err := os.WriteFile(file, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	resolved, err := ResolvePath(otherRoot)
	if err != nil {
		t.Fatal(err)
	}
	view := PiFilteredViewPath(filepath.Join(base, "state"), filepath.Join(base, "pi"))
	first, conflict, err := inspectPiConfiguredDiscovery(otherRoot, resolved, sourceSkills, view)
	if err != nil || conflict != nil || first.Status != "directory" {
		t.Fatalf("first %+v %+v %v", first, conflict, err)
	}
	if err := os.WriteFile(file, []byte("second"), 0600); err != nil {
		t.Fatal(err)
	}
	second, conflict, err := inspectPiConfiguredDiscovery(otherRoot, resolved, sourceSkills, view)
	if err != nil || conflict != nil || first.SnapshotSHA256 == second.SnapshotSHA256 {
		t.Fatalf("content change %+v %+v %v", second, conflict, err)
	}
}
