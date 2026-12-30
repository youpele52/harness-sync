package opencode

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// OpenCode always names its delegates, which Antigravity cannot enforce.
func TestAntigravityNeverDelegatesFromOpenCode(t *testing.T) {
	root := t.TempDir()
	for name, text := range map[string]string{
		"opencode.json":      `{"permission": {"webfetch": "deny"}}`,
		"agents/helper.md":   "---\ndescription: Helps\nmode: subagent\n---\nText\n",
		"agents/research.md": "---\ndescription: Finds\nmode: subagent\n---\nText\n",
		"agents/lead.md":     "---\ndescription: Leads\nmode: subagent\ndelegates: [helper, research]\ntools: {bash: false}\n---\nText\n",
	} {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	_, _, agents, err := InspectRendered(root, func(string) bool { return true }, "antigravity")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, agent := range agents {
		seen[agent.Name] = true
		if strings.Contains(agent.Content, "invoke_subagent") || strings.Contains(agent.Content, "Delegation guidance") || !strings.Contains(agent.Content, "send_message") || !strings.Contains(agent.Content, "\ninheritMcp: true\n") {
			t.Errorf("%s: %s", agent.Name, agent.Content)
		}
		if agent.Name != "lead" {
			continue
		}
		warnings := strings.Join(agent.Warnings, "\n")
		if !strings.Contains(agent.Content, "tools: [read_file, edit_file, write_file, send_message]\nexcludeDefaultComponents: true\n") || !strings.Contains(warnings, "cannot start `helper`, `research-custom` there") || !strings.Contains(warnings, "Antigravity has no search tool") {
			t.Errorf("%s\n%s", agent.Content, warnings)
		}
	}
	if !seen["research-custom"] || !seen["lead"] {
		t.Fatal(seen)
	}
}
