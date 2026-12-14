package native

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevinRejectsLegacyRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".codeium", "windsurf")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect("devin-local", root); err == nil {
		t.Fatal("legacy source root accepted")
	}
}

func TestDevinDirectoryProfileAndAmbiguity(t *testing.T) {
	root := t.TempDir()
	agent := filepath.Join(root, "agents", "review")
	if err := os.MkdirAll(agent, 0700); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: review\ndescription: Review\n---\nPrompt\n"
	if err := os.WriteFile(filepath.Join(agent, "AGENT.md"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := Inspect("devin-local", root)
	if err != nil || len(got.Agents) != 1 || got.Agents[0] != "review" || got.PromotionEligible {
		t.Fatalf("inventory %+v: %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(agent, "AGENTS.md"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = Inspect("devin-local", root)
	if err != nil || len(got.Agents) != 0 || len(got.Issues) != 1 || !strings.Contains(got.Issues[0].Reason, "ambiguous") {
		t.Fatalf("ambiguous inventory %+v: %v", got, err)
	}
}
