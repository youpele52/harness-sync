//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPiSourceContinuesSkillsWhileAgentRecognitionUnverified(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("USERPROFILE", base)
	source, target, stateDir := filepath.Join(base, "pi"), filepath.Join(base, "target"), filepath.Join(base, "state")
	otherTarget := filepath.Join(base, "other-target")
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "agents", "nested"), target, otherTarget} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for file, content := range map[string]string{
		filepath.Join(source, "skills", "portable", "SKILL.md"): "---\nname: portable\ndescription: Portable\n---\nBody\n",
		filepath.Join(source, "agents", "nested", "review.md"):  "---\nname: review\ndescription: Review\n---\nBody\n",
	} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, base)
	for _, targetName := range []string{"opencode", "cursor"} {
		args := []string{"--dry-run", "--source", "pi", "--source-root", source, "--state-dir", stateDir, "--inspect-target", targetName, "--target-root", target, "--report"}
		var out, stderr bytes.Buffer
		if code := Run(args, &out, &stderr); code != 0 {
			t.Fatalf("%s exit %d: %s %s", targetName, code, &out, &stderr)
		}
		var report preview
		if err := json.Unmarshal(out.Bytes(), &report); err != nil {
			t.Fatal(err)
		}
		inspection := report.TargetInspection
		if inspection == nil || inspection.ReadyForApply || len(inspection.Intents.Operations) != 1 || inspection.Intents.Operations[0].Kind != "link" || len(inspection.Skipped) != 1 || inspection.Skipped[0].Artifact != "source-agent" || report.PiSource == nil || len(report.PiSource.Agents) != 0 {
			t.Fatalf("%s report %+v", targetName, report)
		}
	}
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source", "pi", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "opencode", "--inspect-target", "cursor", "--target-root-for", "opencode=" + target, "--target-root-for", "cursor=" + otherTarget, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("combined exit %d: %s %s", code, &out, &stderr)
	}
	var combined preview
	if err := json.Unmarshal(out.Bytes(), &combined); err != nil || combined.TargetInspection == nil || combined.TargetInspection.ReadyForApply || len(combined.TargetInspection.Intents.Operations) != 2 || len(combined.TargetInspection.Skipped) != 2 {
		t.Fatalf("combined Pi report %+v: %v", combined, err)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("inspection changed fixture")
	}
}
