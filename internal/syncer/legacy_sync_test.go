//go:build darwin || linux

package syncer

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/state"
)

func TestVerifiedLegacyMatchesRemainUnclaimed(t *testing.T) {
	for _, tc := range []struct {
		name, kind, value, status string
	}{
		{name: "skill link", kind: "link", value: "source", status: "candidate"},
		{name: "generated agent", kind: "file", value: fmt.Sprintf("%x", sha256.Sum256([]byte("same"))), status: "candidate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			destination := filepath.Join(dir, "item")
			value := tc.value
			target := filepath.Join(dir, tc.value)
			if tc.kind == "file" {
				if err := os.WriteFile(target, []byte("same"), 0600); err != nil {
					t.Fatal(err)
				}
			} else {
				target = filepath.Join(dir, "source")
				value = target
			}
			if err := os.Symlink(target, destination); err != nil {
				t.Fatal(err)
			}
			b := testLegacyBatch(destination, target, tc.status)
			if err := b.group("claude-code", dir, "", []plan.DesiredOutput{{Destination: destination, Kind: tc.kind, Value: value}}); err != nil {
				t.Fatal(err)
			}
			if len(b.report.Operations) != 0 || len(b.report.Conflicts) != 0 || len(b.report.Stale) != 0 {
				t.Fatalf("matching legacy output was not a no-op: %+v", b.report)
			}
		})
	}
}

func TestExactUnownedOutputsRemainUnclaimed(t *testing.T) {
	for _, kind := range []string{"link", "file", "copy"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			destination := filepath.Join(dir, "item")
			wanted := plan.DesiredOutput{Destination: destination, Kind: kind}
			switch kind {
			case "link":
				wanted.Value = filepath.Join(dir, "source")
				if err := os.Symlink(wanted.Value, destination); err != nil {
					t.Fatal(err)
				}
			case "file":
				data := []byte("same")
				wanted.Value = fmt.Sprintf("%x", sha256.Sum256(data))
				if err := os.WriteFile(destination, data, 0600); err != nil {
					t.Fatal(err)
				}
			case "copy":
				if err := os.Mkdir(destination, 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(destination, "asset"), []byte("same"), 0600); err != nil {
					t.Fatal(err)
				}
				var err error
				wanted.Value, err = skillcopy.Digest(destination)
				if err != nil {
					t.Fatal(err)
				}
			}
			b := testLegacyBatch(destination, "", "")
			if err := b.group("claude-code", dir, "", []plan.DesiredOutput{wanted}); err != nil {
				t.Fatal(err)
			}
			if len(b.report.Operations) != 0 || len(b.report.Conflicts) != 0 || len(b.report.Stale) != 0 || len(b.owned) != 0 {
				t.Fatalf("exact unowned output was not left alone: %+v", b.report)
			}
		})
	}
}

func TestDifferingUnownedOutputStillConflicts(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "item.md")
	if err := os.WriteFile(destination, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	b := testLegacyBatch(destination, "", "")
	desired := plan.DesiredOutput{Destination: destination, Kind: "file", Value: fmt.Sprintf("%x", sha256.Sum256([]byte("new")))}
	if err := b.group("claude-code", dir, ".md", []plan.DesiredOutput{desired}); err != nil {
		t.Fatal(err)
	}
	if len(b.report.Conflicts) != 1 || len(b.report.Operations) != 0 {
		t.Fatalf("differing unowned output was not protected: %+v", b.report)
	}
}

func TestChangedVerifiedLegacyAgentPlansSafeUpdate(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "agent.md")
	target := filepath.Join(dir, "generated.md")
	if err := os.WriteFile(target, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, destination); err != nil {
		t.Fatal(err)
	}
	value := fmt.Sprintf("%x", sha256.Sum256([]byte("new")))
	b := testLegacyBatch(destination, target, "changed")
	b.payload[destination] = []byte("new")
	if err := b.group("claude-code", dir, ".md", []plan.DesiredOutput{{Destination: destination, Kind: "file", Value: value}}); err != nil {
		t.Fatal(err)
	}
	if len(b.report.Operations) != 1 || b.report.Operations[0].Action != "update" || b.report.Operations[0].Precondition.Kind != "link" || b.report.Operations[0].Precondition.Target != target || len(b.report.Conflicts) != 0 {
		t.Fatalf("expected verified link update: %+v", b.report)
	}
}

func testLegacyBatch(destination, target, status string) *batch {
	return &batch{
		Options:      Options{},
		report:       &Report{Operations: []plan.Intent{}, Conflicts: []plan.IntentConflict{}, Stale: []string{}},
		owned:        map[string]state.OwnedEntry{},
		payload:      map[string][]byte{},
		legacy:       map[string]string{destination: target},
		legacyStatus: map[string]string{destination: status},
		observed:     map[string]plan.ObservedOutput{},
	}
}
