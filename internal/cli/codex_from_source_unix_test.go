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

func TestPiSourceToCodexContinuesSkillsWithoutUnverifiedAgents(t *testing.T) {
	base := t.TempDir()
	t.Setenv("HOME", base)
	t.Setenv("USERPROFILE", base)
	source, config, skills, stateDir := filepath.Join(base, "pi"), filepath.Join(base, "codex"), filepath.Join(base, "codex-skills"), filepath.Join(base, "state")
	for _, dir := range []string{filepath.Join(source, "skills", "portable"), filepath.Join(source, "agents"), filepath.Join(config, "agents"), skills} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for file, content := range map[string]string{
		filepath.Join(source, "skills", "portable", "SKILL.md"): "---\nname: portable\ndescription: Portable\n---\nBody\n",
		filepath.Join(source, "agents", "review.md"):            "---\nname: review\ndescription: Review\n---\nBody\n",
	} {
		if err := os.WriteFile(file, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, base)
	args := []string{"--dry-run", "--source", "pi", "--source-root", source, "--state-dir", stateDir, "--inspect-target", "codex", "--target-root", config, "--target-skills-root", skills, "--report"}
	var out, stderr bytes.Buffer
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	inspection := report.TargetInspection
	if inspection == nil || inspection.ReadyForApply || len(inspection.Intents.Operations) != 1 || inspection.Intents.Operations[0].Destination != filepath.Join(skills, "portable") || len(inspection.Skipped) != 1 || inspection.Skipped[0].Artifact != "source-agent" {
		t.Fatalf("report %+v", report)
	}
	out.Reset()
	stderr.Reset()
	if code := Run(append(args, "--prune"), &out, &stderr); code != 3 || !strings.Contains(out.String(), "source promotion is unverified") {
		t.Fatalf("prune exit %d: %s %s", code, &out, &stderr)
	}
	if !reflect.DeepEqual(snapshot(t, base), before) {
		t.Fatal("inspection changed fixture")
	}
}
