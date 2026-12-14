//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func TestRestrictedStatusDetectsSamePathSourceReplacement(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "target"), filepath.Join(base, "state")
	makeSource := func() {
		t.Helper()
		for _, dir := range []string{filepath.Join(source, "skills"), filepath.Join(source, "agents")} {
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(source, "opencode.json"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	makeSource()
	for _, dir := range []string{target, stateDir} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := securefs.RootIdentity(root)
	root.Close()
	if err != nil {
		t.Fatal(err)
	}
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "fixture", LastTransaction: "fixture-transaction", LastAppliedSource: "opencode", LastAppliedRoots: []state.SourceRoot{{Path: source, Identity: identity}}, Entries: []state.OwnedEntry{}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "manifest.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--status", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "claude-code", "--target-root", target, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("initial exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection == nil || report.TargetInspection.SourceTransition == nil || report.TargetInspection.SourceTransition.State != "identity_matches" {
		t.Fatalf("initial report %+v", report)
	}
	if err := os.Rename(source, filepath.Join(base, "old-source")); err != nil {
		t.Fatal(err)
	}
	makeSource()
	before := snapshot(t, base)
	out.Reset()
	stderr.Reset()
	if code := Run(args, &out, &stderr); code != 3 {
		t.Fatalf("replacement exit %d: %s %s", code, &out, &stderr)
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Status != "drift" || report.TargetInspection == nil || report.TargetInspection.SourceTransition == nil || report.TargetInspection.SourceTransition.State != "changed" || !report.TargetInspection.SourceTransition.RequiresReviewedPlan {
		t.Fatalf("replacement report %+v", report)
	}
	if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
		t.Fatalf("status changed fixture: %v", after)
	}
}
