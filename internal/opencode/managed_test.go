package opencode

import (
	"strings"
	"testing"
)

func TestInspectRejectsGeneratedSourceAgent(t *testing.T) {
	root := fixture(t, map[string]string{
		"opencode.json":     `{}`,
		"agents/example.md": "---\nname: example\ndescription: Example\n---\n\n<!-- harness-sync:managed version=2 target=claude source=agents/example.md -->\n\nPrompt\n",
	})
	_, _, err := Inspect(root, func(string) bool { return false })
	if err == nil || !strings.Contains(err.Error(), "generated harness-sync") {
		t.Fatalf("error: %v", err)
	}
}

func TestAdapterRejectsAmbiguousToolAliases(t *testing.T) {
	doc := document{name: "example", metadata: map[string]any{"description": "Example", "tools": map[string]any{"glob": true, "find": false}}}
	if _, err := renderAdapter(doc, []string{"example"}, "claude"); err == nil {
		t.Fatal("ambiguous aliases accepted")
	}
}
