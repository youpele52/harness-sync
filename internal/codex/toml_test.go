package codex

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseAgentTOMLRestrictedStrings(t *testing.T) {
	data := []byte("# example\nname = \"review\"\ndescription = \"Review \\\"quoted\\\" text\" # note\ndeveloper_instructions = \"Line one\\nLine two\"\n")
	got, err := parseAgentTOML(data)
	if err != nil || got["name"] != "review" || got["description"] != `Review "quoted" text` || got["developer_instructions"] != "Line one\nLine two" {
		t.Fatalf("fields %+v: %v", got, err)
	}
	for _, text := range []string{
		"name = \"x\"\nname = \"y\"\n", "[profile]\nname = \"x\"\n", "name = '''multiline'''\n", "name = \"\\x41\"\n", "name = \"x\" trailing\n",
	} {
		if _, err := parseAgentTOML([]byte(text)); err == nil {
			t.Fatalf("accepted %q", text)
		}
	}
}

func TestParseAgentTOMLRetainsNonStringFields(t *testing.T) {
	data := []byte("name = \"review\"\ndescription = \"Review\"\ndeveloper_instructions = \"Prompt\"\ntools = [\"read\", \"search\"]\n[permissions]\nnetwork = false\n")
	fields, err := parseAgentTOML(data)
	if err != nil {
		t.Fatal(err)
	}
	tools, ok := fields["tools"].([]any)
	if !ok || len(tools) != 2 || tools[0] != "read" {
		t.Fatalf("tools not retained: %+v", fields)
	}
	permissions, ok := fields["permissions"].(map[string]any)
	if !ok || permissions["network"] != false {
		t.Fatalf("table not retained: %+v", fields)
	}
	duplicate := append(append([]byte{}, data...), []byte("network = true\n")...)
	if _, err := parseAgentTOML(duplicate); err == nil {
		t.Fatal("duplicate nested TOML key accepted")
	}
}

func TestInspectCodexAgentSubsetAndRejectGenerated(t *testing.T) {
	home := t.TempDir()
	config := filepath.Join(home, "codex")
	if err := os.MkdirAll(filepath.Join(config, "agents"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(config, "agents", "review.toml")
	body := "name = \"review\"\ndescription = \"Review\"\ndeveloper_instructions = \"Prompt\"\nmodel = \"custom\"\ntools = [\"read\"]\n[permissions]\nnetwork = false\n"
	if err := os.WriteFile(file, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := InspectSource(home, config)
	if err != nil || len(got.Agents) != 1 || got.Agents[0] != "review" || len(got.AgentDocuments) != 1 || got.PromotionEligible {
		t.Fatalf("inventory %+v: %v", got, err)
	}
	if !strings.Contains(strings.Join(got.Warnings, " "), `field "permissions" is retained`) || !strings.Contains(strings.Join(got.Warnings, " "), `field "tools" is retained`) {
		t.Fatalf("missing metadata warnings: %+v", got.Warnings)
	}
	if err := os.WriteFile(file, []byte("# harness-sync:managed version=2 target=codex source=agents/review.md\n"+body), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectSource(home, config); err == nil || !strings.Contains(err.Error(), "generated") {
		t.Fatalf("error %v", err)
	}
}
