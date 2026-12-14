//go:build darwin || linux

package plan

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/state"
)

func TestInspectionRejectsStateInsideSource(t *testing.T) {
	base := t.TempDir()
	source, target := filepath.Join(base, "source"), filepath.Join(base, "target")
	if err := os.Mkdir(source, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(target)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	_, err = InspectExistingTargetsWithoutState(filepath.Join(source, "state"), []*os.Root{root}, []string{source}, nil, nil, []TargetOutputScope{{Root: target, Artifact: "skill"}}, false)
	if err == nil || !strings.Contains(err.Error(), "source and state paths overlap") {
		t.Fatalf("overlap error %v", err)
	}
}

func TestInspectMultipleTargetsBlocksAllOnConflict(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"state", "source", "skills", "agents"} {
		if err := os.Mkdir(filepath.Join(base, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	stateRoot, err := os.OpenRoot(filepath.Join(base, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer stateRoot.Close()
	skillsRoot, err := os.OpenRoot(filepath.Join(base, "skills"))
	if err != nil {
		t.Fatal(err)
	}
	defer skillsRoot.Close()
	agentsRoot, err := os.OpenRoot(filepath.Join(base, "agents"))
	if err != nil {
		t.Fatal(err)
	}
	defer agentsRoot.Close()
	foreign := filepath.Join(base, "agents", "review.toml")
	if err := os.WriteFile(foreign, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	observed, err := ObserveDestination(agentsRoot, "review.toml", false)
	if err != nil {
		t.Fatal(err)
	}
	desired := []DesiredOutput{{Destination: filepath.Join(base, "skills", "example"), Kind: "link", Value: filepath.Join(base, "source", "example")}, {Destination: foreign, Kind: "file", Value: observed.Object.ContentSHA256}}
	preview, err := InspectExistingTargets(stateRoot, []*os.Root{skillsRoot, agentsRoot}, []string{filepath.Join(base, "source")}, desired, []TargetOutputScope{{Root: skillsRoot.Name(), Artifact: "skill"}, {Root: agentsRoot.Name(), Artifact: "agent", Suffix: ".toml"}}, false, false)
	if err != nil || !preview.Intents.Blocked || preview.ReadyForApply || len(preview.Intents.Operations) != 1 || len(preview.Intents.Conflicts) != 1 {
		t.Fatalf("preview %+v: %v", preview, err)
	}
	if operations, err := preview.Intents.ReadyOperations(); err == nil || len(operations) != 0 {
		t.Fatal("one target conflict allowed other target operations")
	}
}

func TestInspectTargetRejectsManifestParentAlias(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{"state", "source", "target"} {
		if err := os.Mkdir(filepath.Join(base, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	alias := filepath.Join(base, "alias")
	if err := os.Symlink("target", alias); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "fixture", LastTransaction: "fixture-transaction", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: filepath.Join(base, "source"), Identity: "fixture-source"}}, Entries: []state.OwnedEntry{{Destination: filepath.Join(alias, "item"), Kind: "file", Identity: "fixture", ContentSHA256: strings.Repeat("a", 64)}}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "state", "manifest.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	stateRoot, err := os.OpenRoot(filepath.Join(base, "state"))
	if err != nil {
		t.Fatal(err)
	}
	defer stateRoot.Close()
	targetRoot, err := os.OpenRoot(filepath.Join(base, "target"))
	if err != nil {
		t.Fatal(err)
	}
	defer targetRoot.Close()
	if _, err := InspectExistingTarget(stateRoot, targetRoot, []string{filepath.Join(base, "source")}, nil, []TargetOutputScope{{Root: targetRoot.Name(), Artifact: "agent", Suffix: ".md"}}, false, false); err == nil || !strings.Contains(err.Error(), "ambiguous destination alias") {
		t.Fatalf("error %v", err)
	}
}
