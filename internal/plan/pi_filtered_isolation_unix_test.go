//go:build darwin || linux

package plan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPiOtherTargetViewIsNotSilentlyReused(t *testing.T) {
	base := t.TempDir()
	piRoot, otherRoot := filepath.Join(base, "pi-one"), filepath.Join(base, "pi-two")
	statePath, sourceSkills := filepath.Join(base, "state"), filepath.Join(base, "source", "skills")
	if err := os.Mkdir(piRoot, 0700); err != nil {
		t.Fatal(err)
	}
	selected, other := PiFilteredViewPath(statePath, piRoot), PiFilteredViewPath(statePath, otherRoot)
	data, err := json.Marshal(map[string]any{"skills": []string{other}})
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
	settings, _, conflict, err := inspectPiSettings(root, nil, selected, []string{"portable"})
	if err != nil || conflict != nil {
		t.Fatalf("settings %+v: %v", settings, err)
	}
	conflict, err = inspectPiExposure(root, sourceSkills, selected, []string{"portable"}, &settings)
	if err != nil || conflict == nil || !strings.Contains(conflict.Reason, "another filtered-view") {
		t.Fatalf("other view not blocked: %+v %v", conflict, err)
	}
}
