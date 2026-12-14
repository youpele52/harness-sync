//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

func TestRestrictedPruneInspectionNeverDeletes(t *testing.T) {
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
	stale := filepath.Join(target, "agents", "stale.md")
	if err := os.WriteFile(stale, []byte("owned fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	targetRoot, err := os.OpenRoot(target)
	if err != nil {
		t.Fatal(err)
	}
	observation, err := plan.ObserveDestination(targetRoot, "agents/stale.md", false)
	targetRoot.Close()
	if err != nil {
		t.Fatal(err)
	}
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "fixture", LastTransaction: "fixture-transaction", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: source, Identity: "fixture-source"}}, Entries: []state.OwnedEntry{observation.Object}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "manifest.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "claude-code", "--target-root", target, "--report"}
	for _, prune := range []bool{false, true} {
		var out, stderr bytes.Buffer
		invocation := append([]string{}, args...)
		if prune {
			invocation = append(invocation, "--prune")
		}
		if code := Run(invocation, &out, &stderr); code != 0 {
			t.Fatalf("exit %d: %s %s", code, &out, &stderr)
		}
		var report preview
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		if report.TargetInspection == nil || report.TargetInspection.ReadyForApply || report.TargetInspection.PruneRequested != prune || len(report.TargetInspection.Intents.Stale) != 1 {
			t.Fatalf("report %+v", report)
		}
		operations := report.TargetInspection.Intents.Operations
		if (!prune && len(operations) != 0) || (prune && (len(operations) != 1 || operations[0].Action != "remove")) {
			t.Fatalf("operations %+v", operations)
		}
	}
	statusArgs := append([]string{}, args...)
	statusArgs[0] = "--status"
	statusArgs = append(statusArgs, "--prune")
	var statusOut, statusErr bytes.Buffer
	if code := Run(statusArgs, &statusOut, &statusErr); code != 3 {
		t.Fatalf("status exit %d: %s %s", code, &statusOut, &statusErr)
	}
	var statusReport preview
	if err := json.Unmarshal(statusOut.Bytes(), &statusReport); err != nil {
		t.Fatal(err)
	}
	if statusReport.Mode != "status" || statusReport.Status != "drift" || statusReport.TargetInspection == nil || !statusReport.TargetInspection.PruneRequested || statusReport.TargetInspection.PruneEffective || len(statusReport.TargetInspection.Intents.Operations) != 0 || !strings.Contains(strings.Join(statusReport.TargetInspection.Warnings, " "), "--prune is ignored with --status") {
		t.Fatalf("status report %+v", statusReport)
	}
	if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
		t.Fatalf("inspection modified fixture: %v", after)
	}
}
