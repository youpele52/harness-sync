//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

func TestNonDefaultExcludedSkillRemainsProtected(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "target"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "browser"), filepath.Join(target, "skills"), filepath.Join(target, "agents"), stateDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(source, "skills", "browser", "SKILL.md"), []byte("---\ndescription: Browser only\n---\nbrowser_click\n"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(target, "skills", "browser")
	if err := os.Symlink(filepath.Join(source, "skills", "browser"), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	targetRoot, err := os.OpenRoot(target)
	if err != nil {
		t.Fatal(err)
	}
	observed, err := plan.ObserveDestination(targetRoot, "skills/browser", false)
	targetRoot.Close()
	if err != nil {
		t.Fatal(err)
	}
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "fixture", LastTransaction: "fixture-txn", LastAppliedSource: "claude-code", LastAppliedRoots: []state.SourceRoot{{Path: source, Identity: "fixture-source"}}, Entries: []state.OwnedEntry{observed.Object}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "manifest.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source", "claude-code", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "opencode", "--target-root", target, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection == nil || len(report.TargetInspection.Skipped) != 1 || report.TargetInspection.Skipped[0].Name != "browser" || len(report.TargetInspection.Intents.Stale) != 0 || len(report.TargetInspection.Intents.Operations) != 0 {
		t.Fatalf("report %+v", report)
	}
	if actual, err := os.Readlink(link); err != nil || actual != filepath.Join(source, "skills", "browser") {
		t.Fatalf("link changed: %s %v", actual, err)
	}
}
