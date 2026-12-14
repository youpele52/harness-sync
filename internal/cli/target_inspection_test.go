package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestRestrictedClaudeTargetInspectionIsReadOnlyAndBlockedByForeignLink(t *testing.T) {
	root := t.TempDir()
	source, target, stateDir := filepath.Join(root, "source"), filepath.Join(root, "target"), filepath.Join(root, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents"), filepath.Join(target, "skills"), filepath.Join(target, "agents"), stateDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		filepath.Join(source, "opencode.json"):                 `{}`,
		filepath.Join(source, "skills", "example", "SKILL.md"): "---\ndescription: Example skill\n---\nBody\n",
		filepath.Join(source, "agents", "review.md"):           "---\ndescription: Reviewer\n---\nBody\n",
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "claude-code", "--target-root", target, "--report"}
	before := snapshot(t, root)
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection == nil || report.TargetInspection.ReadyForApply || report.TargetInspection.Intents.Blocked || len(report.TargetInspection.Capabilities) != 2 || report.TargetInspection.Capabilities[0].Status != "not_checked" || len(report.TargetInspection.Intents.Operations) != 2 || len(report.RenderedAgents) != 1 {
		t.Fatalf("report: %+v", report)
	}
	if after := snapshot(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: %v", after)
	}
	link := filepath.Join(target, "skills", "example")
	if err := os.Symlink(filepath.Join(source, "skills", "example"), link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(args, &out, &stderr); code != 3 {
		t.Fatalf("foreign link exit %d: %s %s", code, &out, &stderr)
	}
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection == nil || !report.TargetInspection.Intents.Blocked || len(report.TargetInspection.Intents.Conflicts) != 1 {
		t.Fatalf("report: %+v", report)
	}
	if actual, err := os.Readlink(link); err != nil || actual != filepath.Join(source, "skills", "example") {
		t.Fatalf("foreign link changed: %s %v", actual, err)
	}
}
