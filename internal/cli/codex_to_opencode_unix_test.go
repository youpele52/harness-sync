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

func TestCodexSourceProducesReadOnlyOpenCodeTargetCandidates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config := filepath.Join(home, "codex")
	skill := filepath.Join(home, ".agents", "skills", "example")
	target := filepath.Join(home, "opencode")
	for _, dir := range []string{filepath.Join(config, "agents"), skill, filepath.Join(target, "skills"), filepath.Join(target, "agents")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: example\ndescription: Example\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "agents", "review.toml"), []byte("name = \"review\"\ndescription = \"Review\"\ndeveloper_instructions = \"Body\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, home)
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source", "codex", "--source-root", config, "--state-dir", filepath.Join(home, "state"), "--inspect-target", "opencode", "--target-root", target, "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.Source != "codex" || report.TargetInspection == nil || report.TargetInspection.Target != "opencode" || report.TargetInspection.ReadyForApply || len(report.TargetInspection.Intents.Operations) != 2 {
		t.Fatalf("report %+v", report)
	}
	if after := snapshot(t, home); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: %v", after)
	}
}
