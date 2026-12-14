package codex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectSourceKeepsCodexHomeSeparateFromSkills(t *testing.T) {
	home := t.TempDir()
	config := filepath.Join(home, "custom-codex")
	skill := filepath.Join(home, ".agents", "skills", "example")
	if err := os.MkdirAll(skill, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(config, "agents"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "SKILL.md"), []byte("---\nname: example\ndescription: Example\n---\nBody\n"), 0600); err != nil {
		t.Fatal(err)
	}
	agent := filepath.Join(config, "agents", "review.toml")
	if err := os.WriteFile(agent, []byte("name = \"review\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := InspectSource(home, config)
	if err != nil || got.SkillRoot != filepath.Join(home, ".agents", "skills") || len(got.Skills) != 1 || got.Skills[0] != "example" || len(got.Agents) != 0 || len(got.Issues) != 1 || !strings.Contains(got.Issues[0].Reason, "missing required") || got.PromotionEligible {
		t.Fatalf("inventory %+v: %v", got, err)
	}
	data, err := os.ReadFile(agent)
	if err != nil || string(data) != "name = \"review\"\n" {
		t.Fatalf("source modified: %v", err)
	}
}

func TestInspectSourceRejectsMissingConfig(t *testing.T) {
	home := t.TempDir()
	if _, err := InspectSource(home, filepath.Join(home, "missing")); err == nil {
		t.Fatal("missing selected source accepted")
	}
}
