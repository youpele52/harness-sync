package mdsource

import (
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/markdown"
)

// Repeated here, so that a change to the table needs a second look.
var antigravityNative = []string{"read_file", "run_command", "manage_task", "edit_file", "write_file", "search_web", "invoke_subagent", "send_message"}

func antigravityFields(t *testing.T, p *Policy) (tools string, metadata map[string]any) {
	t.Helper()
	doc, err := markdown.Parse([]byte(antigravityTarget.Render("lead", "Lead: \"x\"", p) + "\nBody\n"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, item := range doc.Metadata["tools"].([]any) {
		names = append(names, item.(string))
	}
	return strings.Join(names, " "), doc.Metadata
}

func TestAntigravityRows(t *testing.T) {
	const direct = "read_file run_command manage_task edit_file write_file search_web"
	const every = direct + " invoke_subagent"
	const mcp, noSearch = AntigravityMCPWarning, "Antigravity has no search tool for agents without command access."
	for _, test := range []struct {
		name, source string
		metadata     map[string]any
		tools        string
		inherit      bool
		warn         string
	}{
		{"no limits", "claude-code", nil, every, true, ""},
		{"tools", "claude-code", map[string]any{"tools": "Read, Bash"}, "read_file run_command manage_task send_message", false, mcp},
		{"MCP kept", "claude-code", map[string]any{"disallowedTools": "Bash"}, "read_file edit_file write_file search_web invoke_subagent send_message", true, noSearch},
		{"only MCP denied", "claude-code", map[string]any{"disallowedTools": "mcp__x"}, direct + " send_message", false, "delegation disabled"},
		{"MCP hook", "claude-code", claudeHook("mcp__x"), direct + " send_message", false, "delegation disabled"},
		{"only fetching denied", "claude-code", claudeHook("WebFetch"), every + " send_message", true, "cannot fetch pages"},
		{"search without commands", "claude-code", map[string]any{"tools": "Read, Grep"}, "read_file send_message", false, noSearch},
		{"no tools", "claude-code", map[string]any{"tools": "mcp__x"}, "send_message", false, mcp},
		{"closed", "devin-local", map[string]any{"tools": "x"}, "send_message", false, mcp},
		{"any agent", "claude-code", map[string]any{"tools": "Read, Agent"}, "read_file send_message", false, "delegation disabled"},
		{"named agents", "claude-code", map[string]any{"tools": "Read, Agent(helper)"}, "read_file send_message", false, "cannot start `helper`"},
		{"named agents in Pi", "pi", map[string]any{"tools": "read, subagent", "allowedAgents": "helper"}, "read_file send_message", false, "cannot start `helper`"},
		{"named agents in omp", "omp", map[string]any{"spawns": "helper"}, "read_file run_command manage_task edit_file write_file search_web send_message", true, "cannot start `helper`"},
		{"depth", "pi", map[string]any{"tools": "read, subagent", "maxSubagentDepth": int64(2)}, "read_file send_message", false, "delegation disabled"},
	} {
		p := sourcePolicy(&antigravityTarget, test.source, test.metadata, testSpawns)
		tools, metadata := antigravityFields(t, &p)
		text := strings.Join(p.Warnings, "\n")
		if tools != test.tools || metadata["inheritMcp"] != test.inherit || (metadata["excludeDefaultComponents"] == true) != p.Limited() {
			t.Errorf("%s: %q %v", test.name, tools, metadata)
		}
		if !strings.Contains(text, test.warn) || test.warn == "" && text != "" || strings.Contains(text, " omp") || strings.Contains(text, mcp) != p.NoMCP {
			t.Errorf("%s: %s", test.name, text)
		}
	}
}

// Whatever the policy, only known names are written and searching never turns
// into running commands.
func TestAntigravityWritesOnlyKnownTools(t *testing.T) {
	for tool := range antigravityTools {
		if !slices.Contains(policyTools, tool) {
			t.Error("unknown neutral tool", tool)
		}
	}
	for bits := range 1 << len(policyTools) {
		for _, noMCP := range []bool{false, true} {
			p := Policy{Restricted: true, NoMCP: noMCP}
			for i, tool := range policyTools {
				if bits&(1<<i) != 0 {
					p.Tools = append(p.Tools, tool)
				}
			}
			allowed := slices.Clone(p.Tools)
			tools, metadata := antigravityFields(t, &p)
			names := strings.Fields(tools)
			for _, name := range names {
				if !slices.Contains(antigravityNative, name) {
					t.Fatal("unknown name", name)
				}
			}
			for name, tool := range map[string]string{"run_command": "bash", "manage_task": "bash", "invoke_subagent": "task", "write_file": "write", "edit_file": "edit", "search_web": "web_search", "read_file": "read"} {
				want := slices.Contains(allowed, tool) && !(noMCP && tool == "task")
				if slices.Contains(names, name) != want {
					t.Fatalf("%v gives %v", allowed, names)
				}
			}
			if !slices.Contains(names, "send_message") || metadata["inheritMcp"] != !noMCP || len(slices.Compact(slices.Sorted(slices.Values(names)))) != len(names) {
				t.Fatal(names, metadata)
			}
		}
	}
}

func TestAntigravityAsSource(t *testing.T) {
	every, reading := strings.Join(policyTools, " "), "read grep glob"
	for i, test := range []struct {
		metadata map[string]any
		tools    string
		noMCP    bool
		warn     string
	}{
		{nil, reading, true, "without `tools` can only read"},
		{map[string]any{"inheritMcp": true}, reading, false, "without `tools` can only read"},
		{map[string]any{"tools": "read_file, run_command, manage_task", "inheritMcp": true}, "read bash", false, ""},
		{map[string]any{"tools": list("read_file", "edit_file", "write_file", "search_web", "invoke_subagent", "send_message"), "inheritMcp": true}, "read edit write web_search task", false, ""},
		{map[string]any{"tools": list("read_file")}, "read", true, "`inheritMcp` is not set"},
		{map[string]any{"tools": list("read_file"), "inheritMcp": false}, "read", true, ""},
		{map[string]any{"tools": list("read_file"), "inheritMcp": "yes"}, "", true, "`inheritMcp` cannot be translated safely"},
		{map[string]any{"tools": list("read_file"), "inheritMcp": nil}, "", true, "`inheritMcp` cannot be translated safely"},
		{map[string]any{"tools": list("read_file", "grep_search", "call_mcp_tool"), "inheritMcp": true}, "read", false, "cannot match `grep_search`, `call_mcp_tool`"},
		{map[string]any{"tools": list("send_message"), "inheritMcp": true}, "", false, ""},
		{map[string]any{"tools": list("grep_search")}, "", true, "`tools` cannot be translated safely"},
		{map[string]any{"tools": list()}, "", true, "`tools` cannot be translated safely"},
		{map[string]any{"tools": nil}, "", true, "`tools` cannot be translated safely"},
		{map[string]any{"tools": 3}, "", true, "`tools` cannot be translated safely"},
		{map[string]any{"tools": list("read_file"), "inheritMcp": true, "mcpServers": list("x")}, "read", true, "`mcpServers` cannot be matched"},
		{map[string]any{"tools": list("read_file"), "inheritMcp": true, "excludeDefaultComponents": true, "agents": list("x")}, "read", false, ""},
		{map[string]any{"tools": list("read_file"), "excludeDefaultComponents": "x"}, "", true, "`excludeDefaultComponents` cannot be translated safely"},
		{map[string]any{"tools": list("read_file"), "disallowedTools": "run_command"}, "", true, "`disallowedTools` cannot be translated safely"},
		// Older Gemini CLI files.
		{map[string]any{"kind": "local", "max_turns": 3, "temperature": 1}, reading, true, "without `tools` can only read"},
		{map[string]any{"tools": "*"}, every, false, ""},
		{map[string]any{"tools": list("*"), "mcp_servers": map[string]any{}}, every, true, "`mcp_servers` cannot be matched"},
		{map[string]any{"tools": list("replace", "run_shell_command")}, "", true, "`tools` cannot be translated safely"},
		{map[string]any{"tools": list("read_file", "run_shell_command")}, "read", true, "cannot match `run_shell_command`"},
	} {
		for _, target := range []*PolicyTarget{&ompTarget, &testTarget} {
			p := sourcePolicy(target, "antigravity", test.metadata, testSpawns)
			if strings.Join(p.Allowed(), " ") != test.tools || p.NoMCP != test.noMCP || !strings.Contains(strings.Join(p.Warnings, "\n"), test.warn) {
				t.Errorf("%d %s %v: %+v", i, target.Name, test.metadata, p)
			}
		}
	}
}

func TestAntigravityRoundTrip(t *testing.T) {
	for _, p := range []Policy{
		{},
		{Restricted: true, Tools: []string{"read", "bash", "task"}},
		{Restricted: true, Tools: []string{"read"}, NoMCP: true},
		{NoMCP: true},
	} {
		var want []string
		for _, tool := range p.Allowed() {
			if antigravityTools[tool] != nil && !(p.NoMCP && tool == "task") {
				want = append(want, tool)
			}
		}
		_, metadata := antigravityFields(t, &p)
		back := sourcePolicy(&ompTarget, "antigravity", metadata, testSpawns)
		if !slices.Equal(back.Tools, want) || back.NoMCP != p.NoMCP || len(back.Warnings) != 0 {
			t.Errorf("%+v came back as %+v", p, back)
		}
	}
}
