//go:build darwin || linux

package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPiTargetSkipsUnverifiedAgentsWhilePreviewingSkills(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"source", "pi", "state"} {
		if err := os.Mkdir(filepath.Join(base, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	settings := filepath.Join(base, "pi", "settings.json")
	userSkill := filepath.Join(base, "user-added")
	original := fmt.Sprintf(`{"packages":[],"skills":[%q],"theme":"dark"}`, userSkill)
	if err := os.WriteFile(settings, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	piRoot, err := os.OpenRoot(filepath.Join(base, "pi"))
	if err != nil {
		t.Fatal(err)
	}
	defer piRoot.Close()
	stateRoot, err := os.OpenRoot(filepath.Join(base, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer stateRoot.Close()
	input := PiTargetInput{StatePath: stateRoot.Name(), StateRoot: stateRoot, PiRoot: piRoot, SourceRoot: filepath.Join(base, "source"), PortableSkills: []string{"example"}, SourceAgents: []string{"review"}, Prune: true}
	preview, err := InspectPiTarget(input)
	if err != nil || preview.ReadyForApply || preview.PiAgents == nil || preview.PiAgents.Status != "skipped" || preview.PiSettings == nil || preview.PiSettings.Action != "insert" || len(preview.Skipped) != 1 || len(preview.Intents.Operations) != 0 {
		t.Fatalf("preview %+v: %v", preview, err)
	}
	if !reflect.DeepEqual(preview.PiSettings.UntouchedEntries, []string{userSkill}) || !reflect.DeepEqual(preview.PiSettings.UntouchedFields, []string{"packages", "theme"}) {
		t.Fatalf("settings %+v", preview.PiSettings)
	}
	input.PrepareAgents = true
	input.PreparedAgents = []AgentCandidate{{Name: "review", Content: []byte("profile")}}
	preview, err = InspectPiTarget(input)
	if err != nil || preview.PiAgents == nil || preview.PiAgents.Status != "prepare_unverified" || len(preview.Intents.Operations) != 1 || len(preview.Directories) != 1 {
		t.Fatalf("prepared %+v: %v", preview, err)
	}
	input.PrepareAgents = false
	input.VerifiedCapability = &VerifiedPiCapability{capability: PiCapability{Status: "verified", PiVersion: "fixture-core", ExtensionVersion: "fixture-extension", Platform: "fixture-os", CheckedScope: "fixture recognition", Evidence: "synthetic named recognition fixture"}}
	preview, err = InspectPiTarget(input)
	if err != nil || preview.PiAgents == nil || preview.PiAgents.Status != "verified" || preview.Capabilities[1].Status != "verified" || len(preview.Intents.Operations) != 1 {
		t.Fatalf("synthetic verified pair %+v: %v", preview, err)
	}
	input.ExcludedSkills = []string{"browser"}
	preview, err = InspectPiTarget(input)
	if err != nil || preview.PiFilteredView == nil || len(preview.PiFilteredView.Intents.Operations) != 1 || preview.PiSettings.After != PiFilteredViewPath(stateRoot.Name(), piRoot.Name()) {
		t.Fatalf("filtered preview %+v: %v", preview, err)
	}
	data, err := os.ReadFile(settings)
	if err != nil || string(data) != original {
		t.Fatalf("settings changed: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(base, "pi", "agents")); !os.IsNotExist(err) {
		t.Fatalf("agent directory created: %v", err)
	}
}
