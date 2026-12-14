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

	"harness-sync/internal/state"
)

func TestNonDefaultSourceInspectsOpenCodeAgentsWithoutPruningSkippedSkills(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "claude"), filepath.Join(base, "opencode"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents"), filepath.Join(target, "agents"), filepath.Join(target, "skills"), stateDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		filepath.Join(source, "skills", "example", "SKILL.md"): "---\nname: example\ndescription: Example\n---\nBody\n",
		filepath.Join(source, "agents", "review.md"):           "---\nname: review\ndescription: Review\n---\nBody\n",
		filepath.Join(target, "skills", "old"):                 "preserve",
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "fixture", LastTransaction: "fixture-transaction", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: filepath.Join(base, "old-source"), Identity: "fixture-source"}}, Entries: []state.OwnedEntry{{Destination: filepath.Join(target, "skills", "old"), Kind: "link", Identity: "unverified-fixture", Target: filepath.Join(source, "skills", "old")}}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "manifest.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, base)
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source", "claude-code", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "opencode", "--target-root", target, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var result preview
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.TargetInspection == nil || result.TargetInspection.Target != "opencode" || result.TargetInspection.SourceTransition == nil || result.TargetInspection.SourceTransition.State != "changed" || !result.TargetInspection.SourceTransition.RequiresReviewedPlan || result.TargetInspection.ReadyForApply || len(result.TargetInspection.Intents.Operations) != 2 || len(result.TargetInspection.Intents.Stale) != 0 || !strings.Contains(strings.Join(result.TargetInspection.Warnings, " "), "stale classification skipped") {
		t.Fatalf("report %+v", result)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(append(args, "--prune"), &out, &stderr); code != 3 || !strings.Contains(out.String(), "source promotion is not established") {
		t.Fatalf("prune exit %d: %s %s", code, &out, &stderr)
	}
	if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
		t.Fatalf("inspection changed fixture: %v", after)
	}
}
