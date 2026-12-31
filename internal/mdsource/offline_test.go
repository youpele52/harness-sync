package mdsource

import (
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/markdown"
)

func TestOfflineTargetsKeepNativeDefaults(t *testing.T) {
	docs := Inventory{AgentDocuments: []AgentDocument{{Name: "on", Path: "agents/on.md", Body: "Review this.\n", Metadata: map[string]any{"description": "Review", "model": "private-model"}}}}
	for _, target := range []string{"droid", "kiro"} {
		r, err := RenderNamedTarget(docs, RenderOptions{SourceID: "claude-code", Label: "Claude Code", Target: target})
		if err != nil || len(r.Agents) != 1 || len(r.Skipped) != 0 {
			t.Fatalf("%s: %+v %v", target, r, err)
		}
		a := r.Agents[0]
		parsed, err := markdown.Parse([]byte(a.Content))
		if err != nil || len(parsed.Metadata) != 2 || parsed.Metadata["name"] != "on" || parsed.Metadata["description"] != "Review" || !strings.Contains(parsed.Body, "target="+target) || !strings.HasSuffix(parsed.Body, "Review this.\n") {
			t.Fatalf("%s: %q %v", target, a.Content, err)
		}
		if strings.Contains(a.Content+strings.Join(a.Warnings, " "), "private-model") {
			t.Fatalf("%s leaked a model preference", target)
		}
	}
}

func TestKiroPreferencesStayLocal(t *testing.T) {
	docs := Inventory{AgentDocuments: []AgentDocument{{
		Name: "review", Path: "agents/review.json", Body: "Read this.",
		Metadata: map[string]any{"description": "Review", "model": "private-model", "welcomeMessage": "private-greeting"},
	}}}
	r, err := RenderNamedTarget(docs, RenderOptions{SourceID: "kiro", Label: "Kiro", Target: "droid"})
	if err != nil || len(r.Agents) != 1 || !strings.Contains(r.Agents[0].Content, "Read this.") || strings.Contains(r.Agents[0].Content, "private-") {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestOfflineRoutesWithholdUnverifiedPolicy(t *testing.T) {
	for _, tc := range []struct {
		source, target, key string
		value               any
	}{
		{"claude-code", "droid", "disallowedTools", "Skill"},
		{"claude-code", "kiro", "tools", []any{"WebFetch"}},
		{"antigravity", "kiro", "model", "plain"},
		{"omp", "droid", "spawns", []any{}},
		{"codex", "kiro", "approval_policy", "on-request"},
		{"pi", "droid", "allowNestedSubagents", false},
		{"droid", "omp", "tools", "read-only"},
		{"droid", "omp", "tools", []any{}},
		{"droid", "antigravity", "tools", []any{"Edit"}},
		{"droid", "omp", "mcpServers", []any{}},
		{"kiro", "opencode", "permissions", map[string]any{"shell": "ask"}},
		{"kiro", "droid", "excludedTools", []any{"read_file"}},
		{"kiro", "muse", "includePowers", false},
		{"kiro", "claude", "unknownRule", nil},
	} {
		docs := Inventory{AgentDocuments: []AgentDocument{{Name: "restricted", Body: "Review.", Metadata: map[string]any{"description": "Review", tc.key: tc.value}}}}
		r, err := RenderNamedTarget(docs, RenderOptions{SourceID: tc.source, Label: tc.source, Target: tc.target})
		if err != nil || len(r.Agents) != 0 || !slices.Equal(r.Skipped, []string{"restricted"}) {
			t.Fatalf("%+v: %+v %v", tc, r, err)
		}
	}
}

func TestDroidIntrinsicLimitsAndIssueReservation(t *testing.T) {
	docs := Inventory{
		AgentDocuments: []AgentDocument{{Name: "scout", Path: "droids/scout.md", Body: "Review.", Metadata: map[string]any{"description": "Review"}}},
		Issues:         []Issue{{Path: "droids/scout-custom.md"}},
	}
	for _, target := range []string{"omp", "antigravity", "opencode", "kiro", "claude", "pi", "codex", "grok", "muse", "copilot", "devin-local"} {
		r, err := RenderNamedTarget(docs, RenderOptions{SourceID: "droid", Label: "droid", Target: target})
		if err != nil {
			t.Fatal(err)
		}
		if target != "omp" && target != "antigravity" {
			if len(r.Agents) != 0 || !slices.Equal(r.Skipped, []string{"scout"}) {
				t.Fatalf("%s widened droid permissions: %+v", target, r)
			}
			continue
		}
		if len(r.Agents) != 1 || len(r.Skipped) != 0 {
			t.Fatalf("%s: %+v", target, r)
		}
		a := r.Agents[0]
		if target == "omp" && a.Name != "scout-custom-2" {
			t.Fatalf("reused a withheld name: %+v", a)
		}
		parsed, err := markdown.Parse([]byte(a.Content))
		tools, ok := parsed.Metadata["tools"].([]any)
		if err != nil || !ok || len(tools) == 0 || slices.Contains(tools, any("task")) || slices.Contains(tools, any("ask")) || slices.Contains(tools, any("invoke_subagent")) {
			t.Fatalf("%s: %q %v", target, a.Content, err)
		}
		if target == "antigravity" && parsed.Metadata["excludeDefaultComponents"] != true {
			t.Fatal("default components were not excluded")
		}
	}
}
