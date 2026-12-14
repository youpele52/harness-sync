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
)

func TestClaudeSourceToCursorRestrictedInspectionPreservesSkipped(t *testing.T) {
	base := t.TempDir()
	source, target, stateDir := filepath.Join(base, "source"), filepath.Join(base, "cursor"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "example"), filepath.Join(source, "agents"), target} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for file, content := range map[string]string{
		filepath.Join(source, "skills", "example", "SKILL.md"): "---\nname: example\ndescription: Example\n---\nBody\n",
		filepath.Join(source, "agents", "review.md"):           "---\nname: review\ndescription: Review\nmodel: source-model\n---\nBody\n",
		filepath.Join(source, "agents", "skipped.md"):          "No portable frontmatter\n",
	} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source", "claude-code", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "cursor", "--target-root", target, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	inspection := report.TargetInspection
	if inspection == nil || inspection.ReadyForApply || inspection.Target != "cursor" || len(inspection.Intents.Operations) != 2 || len(inspection.Skipped) != 1 || inspection.Skipped[0].Artifact != "source-agent" || len(report.RenderedAgents) != 1 || !strings.Contains(strings.Join(report.RenderedAgents[0].Warnings, " "), "source field \"model\" is not translated") {
		t.Fatalf("report %+v", report)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(append(args, "--prune"), &out, &stderr); code != 3 || !strings.Contains(out.String(), "prune is unavailable") {
		t.Fatalf("prune exit %d: %s %s", code, &out, &stderr)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("restricted inspection changed fixture")
	}
}
