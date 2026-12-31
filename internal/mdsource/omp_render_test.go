package mdsource

import (
	"encoding/json"
	"strings"
	"testing"

	"harness-sync/internal/agentname"
)

func ompAgent(t *testing.T, source string, metadata map[string]any, others ...string) (string, string) {
	t.Helper()
	meta := map[string]any{"description": "Lead"}
	for key, value := range metadata {
		meta[key] = value
	}
	docs := Inventory{AgentDocuments: []AgentDocument{{Name: "lead", Path: "agents/lead.md", Body: "Body\n", Metadata: meta}}}
	for _, name := range others {
		docs.AgentDocuments = append(docs.AgentDocuments, AgentDocument{Name: name, Path: "agents/" + name + ".md", Body: "Body\n", Metadata: map[string]any{"description": name}})
	}
	result, err := RenderNamedTarget(docs, RenderOptions{SourceID: source, Label: source, Target: "omp"})
	agents := result.Agents
	if err != nil || agents[0].Name != "lead" {
		t.Fatalf("%+v %v", agents, err)
	}
	front, _, _ := strings.Cut(strings.TrimPrefix(agents[0].Content, "---\n"), "---\n")
	if strings.Contains(front, "spawns: []") || strings.Contains(front, "find") {
		t.Fatal(front)
	}
	return strings.TrimPrefix(front, "name: \"lead\"\ndescription: \"Lead\"\n"), strings.Join(agents[0].Warnings, "\n")
}

const (
	direct    = "read, grep, glob, bash, edit, write, web_search, todo, ask, task"
	noMCP     = "mcp: none\n"
	closed    = "tools: []\nmcp: none\n"
	readOnly  = "tools: [read, grep, glob]\nmcp: none\n"
	urlNotice = "`read` can also open URLs"
)

func TestOmpAccessFromClaude(t *testing.T) {
	list := func(items ...any) []any { return items }
	for _, tc := range []struct {
		name   string
		meta   map[string]any
		want   string
		warn   string
		denied bool // expect the URL warning
	}{
		{"no restriction", nil, "", "", false},
		{"null", map[string]any{"tools": nil}, "", "", false},
		{"star", map[string]any{"tools": "*"}, "", "", false},
		{"direct", map[string]any{"tools": "read, GREP, Glob, Bash, Edit, Write"}, "tools: [read, grep, glob, bash, edit, write]\n" + noMCP, "", false},
		{"mapped", map[string]any{"tools": list("MultiEdit", "WebSearch", "TodoWrite", "TodoRead", "AskUserQuestion", "Task")}, "tools: [edit, web_search, todo, ask, task]\n" + noMCP, "", false},
		{"any agent", map[string]any{"tools": "Agent"}, "tools: [task]\n" + noMCP, "", false},
		{"scoped agents", map[string]any{"tools": "Read, Agent(helper, reviewer, ghost)"}, "tools: [read, task]\nspawns: [\"helper\", \"reviewer-custom\"]\n" + noMCP, "`ghost`", false},
		{"unknown agent", map[string]any{"tools": "Read, Task(ghost)"}, "tools: [read]\n" + noMCP, "`ghost`", false},
		{"needs read", map[string]any{"tools": "LS, WebFetch, NotebookRead, Skill, Grep"}, "tools: [grep]\n" + noMCP, "`WebFetch` needs `read`", false},
		{"has read", map[string]any{"tools": "Read, LS, WebFetch, Skill"}, "tools: [read]\n" + noMCP, "", false},
		{"needs edit", map[string]any{"tools": "NotebookEdit"}, closed, "`NotebookEdit` needs `edit`", false},
		{"scoped bash", map[string]any{"tools": "Read, Bash(git diff:*, git log:*)"}, "tools: [read]\n" + noMCP, "`Bash(git diff:*, git log:*)`", false},
		{"mcp", map[string]any{"tools": "Read, mcp__github"}, "tools: [read]\n" + noMCP, "`mcp__github` left out", false},
		{"unknown", map[string]any{"tools": "Read, Magic"}, "tools: [read]\n" + noMCP, "`Magic`", false},
		{"deny only", map[string]any{"disallowedTools": "Write, Edit"}, "tools: [read, grep, glob, bash, web_search, todo, ask, task]\n", "", false},
		{"deny scoped", map[string]any{"disallowedTools": "Bash(rm:*)"}, "tools: [read, grep, glob, edit, write, web_search, todo, ask, task]\n", "removes the whole tool", false},
		{"deny from list", map[string]any{"tools": "Read, Bash", "disallowedTools": list("Bash")}, "tools: [read]\n" + noMCP, "", false},
		{"deny mcp", map[string]any{"disallowedTools": "mcp__github__create"}, "tools: [" + direct + "]\n" + noMCP, "", false},
		{"deny all", map[string]any{"disallowedTools": "*"}, closed, "", false},
		{"deny web", map[string]any{"disallowedTools": "WebFetch"}, "tools: [" + direct + "]\n", "", true},
		{"deny web without read", map[string]any{"tools": "Grep", "disallowedTools": "WebFetch"}, "tools: [grep]\n" + noMCP, "", false},
		{"empty", map[string]any{"tools": ""}, closed, "", false},
		{"empty list", map[string]any{"tools": list()}, closed, "", false},
		{"malformed", map[string]any{"tools": map[string]any{"Read": true}}, closed, "`tools` cannot be translated", false},
		{"malformed item", map[string]any{"tools": list("Read", true)}, closed, "`tools`", false},
		{"unbalanced", map[string]any{"tools": "Read, Bash(git"}, closed, "`tools`", false},
		{"malformed denial", map[string]any{"disallowedTools": true}, closed, "`disallowedTools`", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, warnings := ompAgent(t, "claude-code", tc.meta, "helper", "reviewer")
			if got != tc.want || !strings.Contains(warnings, tc.warn) || strings.Count(warnings, urlNotice) > 1 || strings.Contains(warnings, urlNotice) != tc.denied {
				t.Fatalf("got %q\nwant %q\nwarnings %s", got, tc.want, warnings)
			}
			if !strings.Contains(warnings, "cannot be translated") && strings.Contains(warnings, `"tools" is not translated`) {
				t.Fatal(warnings)
			}
		})
	}
}

func TestOmpAccessFromPi(t *testing.T) {
	number := func(text string) any { return json.Number(text) }
	builtins := "tools: [read, grep, glob, bash, edit, write]\n"
	for _, tc := range []struct {
		name string
		meta map[string]any
		want string
		warn string
	}{
		{"no restriction", nil, "", ""},
		{"mapped", map[string]any{"tools": "read, grep, find, ls, bash, edit, write"}, builtins + noMCP, ""},
		{"ls needs read", map[string]any{"tools": "ls, find"}, "tools: [glob]\n" + noMCP, "`ls` needs `read`"},
		{"dropped", map[string]any{"tools": "read, mcp:github, ./tool.ts, magic"}, "tools: [read]\n" + noMCP, "`mcp:github`, `./tool.ts`, `magic`"},
		{"null", map[string]any{"tools": nil}, closed, ""},
		{"empty", map[string]any{"tools": ""}, closed, ""},
		{"malformed", map[string]any{"tools": true}, closed, "`tools`"},
		{"exclude", map[string]any{"excludeTools": "bash, find"}, "tools: [read, grep, edit, write]\n", ""},
		{"exclude ls", map[string]any{"excludeTools": "ls"}, builtins, ""},
		{"exclude read", map[string]any{"tools": "read, ls, grep", "excludeTools": []any{"read"}}, "tools: [grep]\n" + noMCP, ""},
		{"exclude mcp", map[string]any{"excludeTools": "mcp:github"}, builtins + noMCP, "may be MCP tools"},
		{"agents", map[string]any{"tools": "read, subagent", "allowedAgents": "helper, reviewer, ghost"}, "tools: [read, task]\nspawns: [\"helper\", \"reviewer-custom\"]\n" + noMCP, "`ghost`"},
		{"agents without nesting", map[string]any{"allowedAgents": "helper"}, builtins, ""},
		{"agents with nesting", map[string]any{"allowedAgents": "helper", "allowNestedSubagents": true}, "tools: [read, grep, glob, bash, edit, write, task]\nspawns: [\"helper\"]\n", ""},
		{"no agents", map[string]any{"tools": "read, subagent", "allowedAgents": ""}, "tools: [read]\n" + noMCP, ""},
		{"unknown agents", map[string]any{"tools": "read, subagent", "allowedAgents": "ghost"}, "tools: [read]\n" + noMCP, "`ghost`"},
		{"depth zero", map[string]any{"tools": "read, subagent", "maxSubagentDepth": number("0")}, "tools: [read]\n" + noMCP, ""},
		{"bad depth", map[string]any{"tools": "read, subagent", "maxSubagentDepth": "none"}, "tools: [read]\n" + noMCP, ""},
		{"depth", map[string]any{"tools": "read, subagent", "maxSubagentDepth": number("2")}, "tools: [read, task]\n" + noMCP, "task.maxRecursionDepth"},
		{"extensions", map[string]any{"extensions": []any{}}, noMCP, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, warnings := ompAgent(t, "pi", tc.meta, "helper", "reviewer")
			if got != tc.want || !strings.Contains(warnings, tc.warn) {
				t.Fatalf("got %q\nwant %q\nwarnings %s", got, tc.want, warnings)
			}
		})
	}
	if _, warnings := ompAgent(t, "pi", map[string]any{"excludeTools": "web_search"}); strings.Count(warnings, urlNotice) != 1 {
		t.Fatal(warnings)
	}
}

func TestOmpAccessFromOtherSources(t *testing.T) {
	star := []any{"*"}
	for _, tc := range []struct {
		source, field string
		value         any
		want          string
	}{
		{"codex", "sandbox_mode", "read-only", readOnly},
		{"codex", "sandbox_mode", "danger-full-access", ""},
		{"codex", "sandbox_mode", "workspace-write", closed},
		{"codex", "tools", map[string]any{"web_search": true}, ""},
		{"codex", "features", map[string]any{"shell_tool": false}, closed},
		{"codex", "features", map[string]any{"group": map[string]any{"shell_tool": false}}, closed},
		{"codex", "features", map[string]any{"shell_tool": true}, ""},
		{"grok", "readonly", true, readOnly},
		{"grok", "readonly", false, ""},
		{"grok", "readonly", "yes", closed},
		{"grok", "tools", "read", closed},
		{"antigravity", "tools", star, ""},
		{"antigravity", "tools", []any{"replace"}, closed},
		{"antigravity", "tools", nil, closed},
		{"copilot", "tools", "*", ""},
		{"copilot", "tools", star, ""},
		{"copilot", "tools", []any{"read"}, closed},
		{"copilot", "tools", []any{}, closed},
		{"devin-local", "allowed-tools", []any{"read"}, closed},
		{"devin-local", "tools", "*", closed},
		{"something-new", "tools", "*", closed},
	} {
		got, warnings := ompAgent(t, tc.source, map[string]any{tc.field: tc.value})
		if got != tc.want || (tc.want == closed) != strings.Contains(warnings, "`"+tc.field+"` cannot be translated safely") {
			t.Errorf("%s %s=%v: %q %s", tc.source, tc.field, tc.value, got, warnings)
		}
		unlimited := ""
		if tc.source == "antigravity" { // no list means a few tools there
			unlimited = readOnly
		}
		if got, _ := ompAgent(t, tc.source, nil); got != unlimited {
			t.Errorf("%s without restrictions: %q", tc.source, got)
		}
	}
	// An unmapped field wins over a read-only marker.
	if got, _ := ompAgent(t, "codex", map[string]any{"sandbox_mode": "read-only", "tools": map[string]any{"mystery": false}}); got != closed {
		t.Fatal(got)
	}
}

func TestOmpNamesAndReferences(t *testing.T) {
	docs := Inventory{
		AgentDocuments: []AgentDocument{
			{Name: "reviewer", Path: "agents/reviewer.md", Body: "I am the reviewer agent.\n", Metadata: map[string]any{"description": "Reviews"}},
			{Name: "lead", Path: "agents/lead.md", Body: "Ask @reviewer, then `run reviewer`.\n", Metadata: map[string]any{"description": "Leads"}},
		},
		Issues: []Issue{{Path: "agents/reviewer-custom.md", Reason: "broken"}},
	}
	render := func(target string, hints agentname.Hints) []RenderedAgent {
		t.Helper()
		result, err := RenderNamedTarget(docs, RenderOptions{SourceID: "claude-code", Label: "Claude Code", Target: target, Hints: hints})
		agents := result.Agents
		if err != nil || len(agents) != 2 {
			t.Fatalf("%+v %v", agents, err)
		}
		return agents
	}
	got := map[string]RenderedAgent{}
	for _, agent := range render("omp", agentname.Hints{}) {
		got[agent.Name] = agent
	}
	renamed, lead := got["reviewer-custom-2"], got["lead"]
	if renamed.SourceName != "reviewer" || !strings.Contains(renamed.Content, `name: "reviewer-custom-2"`) || !strings.Contains(renamed.Content, "source=agents%2Freviewer.md") || strings.Contains(strings.Join(renamed.Warnings, " "), "still mentions") {
		t.Fatalf("%+v", renamed)
	}
	if lead.SourceName != "" || !strings.Contains(lead.Content, "Ask @reviewer, then `run reviewer`.") || strings.Count(strings.Join(lead.Warnings, " "), "agent `lead` still mentions `reviewer` (now `reviewer-custom-2`)") != 1 {
		t.Fatalf("%+v", lead)
	}
	for _, agent := range append(render("omp", agentname.Hints{Keep: map[string]bool{"reviewer": true}}), render("claude", agentname.Hints{})...) {
		if agent.SourceName != "" || strings.Contains(strings.Join(agent.Warnings, " "), "still mentions") {
			t.Fatalf("%+v", agent)
		}
	}
}
