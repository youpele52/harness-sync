package mdsource

import (
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

func TestCodexRenderingRoundTripsTOMLSpecialCharacters(t *testing.T) {
	inventory := Inventory{AgentDocuments: []AgentDocument{{Name: "review", Path: "agents/review.md", Body: "Quotes: \"hi\"; less than <; newline\nnext\n", Metadata: map[string]any{"description": "Review <complex> \\ text"}}}}
	rendered, err := RenderTarget(inventory, "fixture", "codex")
	if err != nil || len(rendered) != 1 {
		t.Fatalf("render %+v: %v", rendered, err)
	}
	var decoded map[string]any
	if err := toml.Unmarshal([]byte(rendered[0].Content), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["name"] != "review" || decoded["description"] != inventory.AgentDocuments[0].Metadata["description"] || decoded["developer_instructions"] != inventory.AgentDocuments[0].Body {
		t.Fatalf("round-trip %+v", decoded)
	}
}

func TestRenderTargetReportsUntranslatedFields(t *testing.T) {
	inventory := Inventory{AgentDocuments: []AgentDocument{{Name: "review", Path: "agents/review.md", Body: "Review context.\n", Metadata: map[string]any{"description": "Review changes", "model": "source-model", "tools": []any{"read"}}}}}
	for _, target := range []string{"claude", "codex", "pi", "grok", "antigravity", "copilot", "devin-local", "omp"} {
		rendered, err := RenderTarget(inventory, "fixture source", target)
		if target == "grok" {
			if err != nil || len(rendered) != 0 {
				t.Fatalf("unknown tool limits must be skipped: %+v %v", rendered, err)
			}
			continue
		}
		if err != nil || len(rendered) != 1 || !strings.Contains(rendered[0].Content, "Review context.") || !strings.Contains(rendered[0].Content, "target="+target) {
			t.Fatalf("%s: %+v %v", target, rendered, err)
		}
		warnings := strings.Join(rendered[0].Warnings, " ")
		if !strings.Contains(warnings, `source field "model" is not translated`) || !strings.Contains(warnings, `source field "tools" is not translated`) || !strings.Contains(warnings, "target defaults may differ") {
			t.Fatalf("%s warnings %q", target, warnings)
		}
		if target == "pi" && !strings.Contains(warnings, "extension loading and delegation are not verified") {
			t.Fatalf("Pi warnings %q", warnings)
		}
		if target == "codex" && !strings.Contains(rendered[0].Content, "developer_instructions = ") {
			t.Fatalf("Codex output %q", rendered[0].Content)
		}
	}
	if _, err := RenderTarget(inventory, "fixture source", "unknown"); err == nil {
		t.Fatal("unsupported target accepted")
	}
}
