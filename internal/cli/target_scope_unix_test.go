//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

func TestPruneInspectionPreservesRecordsOutsideAdapterScopes(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "target"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills"), filepath.Join(source, "agents"), filepath.Join(target, "skills"), filepath.Join(target, "agents"), stateDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "opencode.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(target, "settings.json")
	if err := os.WriteFile(foreign, []byte("unrelated"), 0600); err != nil {
		t.Fatal(err)
	}
	targetRoot, err := os.OpenRoot(target)
	if err != nil {
		t.Fatal(err)
	}
	observed, err := plan.ObserveDestination(targetRoot, "settings.json", false)
	targetRoot.Close()
	if err != nil {
		t.Fatal(err)
	}
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "fixture", LastTransaction: "fixture-transaction", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: source, Identity: "fixture-source"}}, Entries: []state.OwnedEntry{observed.Object}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "manifest.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "claude-code", "--target-root", target, "--prune", "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection == nil || len(report.TargetInspection.Intents.Operations) != 0 || len(report.TargetInspection.Intents.Stale) != 0 || !strings.Contains(strings.Join(report.TargetInspection.Warnings, " "), "outside declared output scopes preserved") {
		t.Fatalf("report %+v", report)
	}
	after, err := os.ReadFile(foreign)
	if err != nil || string(after) != "unrelated" {
		t.Fatalf("unrelated file changed: %v", err)
	}
}
