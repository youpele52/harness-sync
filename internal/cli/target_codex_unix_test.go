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

func TestRestrictedCodexInspectionUsesSeparateRootsAndBlocksConflicts(t *testing.T) {
	base := t.TempDir()
	source, codexRoot, skillRoot, stateDir := filepath.Join(base, "source"), filepath.Join(base, "codex"), filepath.Join(base, "shared-skills"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents"), filepath.Join(codexRoot, "agents"), skillRoot, stateDir} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		filepath.Join(source, "opencode.json"):                 `{}`,
		filepath.Join(source, "skills", "example", "SKILL.md"): "---\ndescription: Example\n---\nBody\n",
		filepath.Join(source, "agents", "review.md"):           "---\ndescription: Review\n---\nBody\n",
	} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"--dry-run", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "codex", "--target-root", codexRoot, "--target-skills-root", skillRoot, "--report"}
	before := snapshot(t, base)
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection == nil || report.TargetInspection.Target != "codex" || report.TargetInspection.ReadyForApply || report.TargetInspection.Intents.Blocked || len(report.TargetInspection.Intents.Operations) != 2 {
		t.Fatalf("report %+v", report)
	}
	if after := snapshot(t, base); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: %v", after)
	}
	foreign := filepath.Join(skillRoot, "example")
	if err := os.Symlink(filepath.Join(source, "skills", "example"), foreign); err != nil {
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
		t.Fatalf("report %+v", report)
	}
	if _, err := os.Lstat(filepath.Join(codexRoot, "agents", "review.toml")); !os.IsNotExist(err) {
		t.Fatalf("agent file created: %v", err)
	}
}
