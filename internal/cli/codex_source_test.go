package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCodexSourceSeparatesSkillsAndConfigRoots(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	config := filepath.Join(home, "custom-codex")
	if err := os.MkdirAll(filepath.Join(config, "agents"), 0700); err != nil {
		t.Fatal(err)
	}
	skill := filepath.Join(home, ".agents", "skills", "example")
	if err := os.MkdirAll(skill, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: example\ndescription: Example\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, "agents", "review.toml"), []byte("name = \"review\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, home)
	var out, stderr bytes.Buffer
	args := []string{"--dry-run", "--source", "codex", "--source-root", config, "--state-dir", filepath.Join(home, "state"), "--report"}
	if code := Run(args, &out, &stderr); code != 0 {
		t.Fatalf("exit %d: %s %s", code, &out, &stderr)
	}
	var report preview
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	if report.CodexSource == nil || report.CodexSource.SkillRoot != filepath.Join(home, ".agents", "skills") || len(report.CodexSource.Skills) != 1 || len(report.CodexSource.Agents) != 0 || len(report.CodexSource.Issues) != 1 || report.CodexSource.PromotionEligible {
		t.Fatalf("report: %+v", report)
	}
	if after := snapshot(t, home); !reflect.DeepEqual(before, after) {
		t.Fatalf("fixture changed: %v", after)
	}
}
