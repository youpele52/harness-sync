//go:build darwin || linux

package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"harness-sync/internal/inspection"
	"harness-sync/internal/opencode"
)

func TestMultiTargetPreflightBlocksAllOnForeignConflict(t *testing.T) {
	base := t.TempDir()
	source, claudeRoot, cursorRoot, statePath := filepath.Join(base, "source"), filepath.Join(base, "claude"), filepath.Join(base, "cursor"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents"), filepath.Join(claudeRoot, "skills"), filepath.Join(claudeRoot, "agents"), filepath.Join(cursorRoot, "skills"), filepath.Join(cursorRoot, "agents")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{filepath.Join(source, "opencode.json"): `{}`, filepath.Join(source, "skills", "example", "SKILL.md"): "---\ndescription: Example\n---\nBody\n", filepath.Join(source, "agents", "review.md"): "---\ndescription: Review\n---\nBody\n"} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	inventory, portability, rendered, err := opencode.InspectRenderedMany(source, func(string) bool { return false }, []string{"claude", "cursor"})
	if err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(cursorRoot, "skills", "example")
	if err := os.Symlink(filepath.Join(source, "skills", "example"), foreign); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	result, err := inspection.Inspect(inspection.Request{Source: "opencode", Roots: []string{source}, Skills: filepath.Join(source, "skills"), State: statePath, Agents: inventory.Agents, Portability: portability, Rendered: rendered, Targets: []targetSpec{{Name: "claude-code", Root: claudeRoot}, {Name: "cursor", Root: cursorRoot}}})
	if err != nil || !result.Intents.Blocked || result.ReadyForApply || len(result.Intents.Conflicts) != 1 || len(result.Intents.Operations) != 3 {
		t.Fatalf("inspection %+v: %v", result, err)
	}
	if operations, err := result.Intents.ReadyOperations(); err == nil || len(operations) != 0 {
		t.Fatal("conflict allowed target operations")
	}
	if _, err := os.Lstat(filepath.Join(claudeRoot, "agents", "review.md")); !os.IsNotExist(err) {
		t.Fatalf("target file created: %v", err)
	}
	if target, err := os.Readlink(foreign); err != nil || target != filepath.Join(source, "skills", "example") {
		t.Fatalf("foreign link changed: %s %v", target, err)
	}
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source-root", source, "--state-dir", statePath, "--inspect-target", "claude-code", "--inspect-target", "cursor", "--target-root-for", "claude-code=" + claudeRoot, "--target-root-for", "cursor=" + cursorRoot, "--report"}
	if code := Run(args, &out, &stderr); code != 3 {
		t.Fatalf("CLI exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.TargetInspection == nil || !report.TargetInspection.Intents.Blocked || report.TargetInspection.ReadyForApply || len(report.RenderedTargets) != 2 || len(report.TargetInspection.Capabilities) != 4 || len(report.TargetInspection.Intents.Conflicts) != 1 || report.TargetInspection.Intents.Conflicts[0].Target != "cursor" {
		t.Fatalf("report %+v", report)
	}
	if _, err := os.Lstat(statePath); !os.IsNotExist(err) {
		t.Fatalf("state directory created: %v", err)
	}
}
