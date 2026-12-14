package pi

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectPiSourceKeepsSkillsAndSkipsUnverifiedAgents(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"skills/example/SKILL.md":  "---\nname: example\ndescription: Example\n---\nBody\n",
		"agents/nested/example.md": "---\nname: example\ndescription: Example\n---\nBody\n",
		"agents/flow.chain.md":     "not a profile",
		"settings.json":            `{"packages":["npm:pi-subagents@0.65.0"],"other":true}`,
	}
	for name, data := range files {
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := InspectSource(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Skills) != 1 || got.Skills[0] != "example" || len(got.Agents) != 0 || len(got.Issues) != 1 || !strings.Contains(got.Issues[0].Reason, "skipped") || got.Extension.Status != "unverified" || got.PromotionEligible {
		t.Fatalf("source: %+v", got)
	}
	data, err := os.ReadFile(filepath.Join(root, "settings.json"))
	if err != nil || string(data) != files["settings.json"] {
		t.Fatalf("settings changed: %v", err)
	}
}
