package mdsource

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/agentname"
	"harness-sync/internal/markdown"
)

// grokNative lists every name that Grok 2.0.25 accepts in `tools` and hs may
// write. It is repeated here so that a change to the table needs a second look.
var grokNative = []string{"read_file", "grep", "list_dir", "run_terminal_cmd", "search_replace", "write", "web_search", "todo_write", "Agent"}

func grokFields(t *testing.T, p Policy) (allow, deny []string, metadata map[string]any) {
	t.Helper()
	doc, err := markdown.Parse([]byte(grokTarget.Render("lead", "Lead: \"x\"", &p) + "\nBody\n"))
	if err != nil {
		t.Fatal(err)
	}
	read := func(field string) (names []string) {
		items, _ := doc.Metadata[field].([]any)
		for _, item := range items {
			names = append(names, item.(string))
		}
		return names
	}
	return read("tools"), read("disallowedTools"), doc.Metadata
}

func TestGrokTablesCoverEveryTool(t *testing.T) {
	if !slices.Equal(slices.Sorted(maps.Values(grokAllow)), slices.Sorted(slices.Values(grokNative))) {
		t.Fatal(grokAllow)
	}
	for _, tool := range policyTools {
		if (grokAllow[tool] == "") != (tool == "ask") || (grokDeny[tool] == nil) != (tool == "ask") {
			t.Error("no Grok names for", tool)
		}
		if name := grokAllow[tool]; name != "" && !slices.Contains(grokDeny[tool], name) {
			t.Error("cannot deny", name)
		}
	}
}

// An empty list or one unknown name would give the agent everything.
func TestGrokOutputNeverRemovesItsOwnLimits(t *testing.T) {
	for bits := range 1 << len(policyTools) {
		tools := map[string]bool{}
		for i, tool := range policyTools {
			tools[tool] = bits&(1<<i) != 0
		}
		for _, p := range []Policy{{}, {NoMCP: true}, {Spawns: []string{"a", "b-custom"}}, {NoMCP: true, Spawns: []string{"a"}}} {
			p.SetTools(tools)
			if !tools["task"] {
				p.Spawns = nil
			}
			allow, deny, metadata := grokFields(t, p)
			if len(allow) == 0 {
				t.Fatalf("empty list for %+v", p)
			}
			for _, name := range allow {
				if head, _, _ := strings.Cut(name, "("); !slices.Contains(grokNative, head) || slices.Contains(deny, head) {
					t.Fatalf("%q in %v, denied %v", name, allow, deny)
				}
			}
			for tool, name := range grokAllow {
				placeholder := name == grokPlaceholder && len(allow) == 1
				if !tools[tool] && (slices.ContainsFunc(allow, func(item string) bool { return strings.HasPrefix(item, name) && name != "write" || item == name }) || !slices.Contains(deny, name)) && !placeholder {
					t.Fatalf("%s is not denied by %v / %v", tool, allow, deny)
				}
			}
			mode, hasMode := metadata["capabilityMode"]
			if p.NoMCP != (metadata["mcpInheritance"] == "none") || p.NoMCP != slices.Contains(deny, "use_tool") || hasMode && !p.NoMCP {
				t.Fatalf("MCP: %+v %v", p, metadata)
			}
			want := map[[2]bool]any{{false, false}: "read-only", {false, true}: "read-write", {true, false}: "execute", {true, true}: nil}[[2]bool{tools["bash"], tools["edit"] || tools["write"]}]
			if p.NoMCP && mode != want {
				t.Fatalf("capabilityMode %v, want %v for %+v", mode, want, p)
			}
			if !slices.Contains(deny, "web_fetch") || slices.Contains(deny, "kill_task") == (tools["bash"] || tools["task"]) {
				t.Fatalf("%+v denies %v", p, deny)
			}
		}
	}
}

func TestGrokRows(t *testing.T) {
	all := strings.Join(grokNative, ", ")
	for name, test := range map[string]struct {
		source   string
		metadata map[string]any
		tools    string
		noMCP    bool
		mode     any
	}{
		"no limit":            {"claude-code", nil, "", false, nil},
		"tools":               {"claude-code", map[string]any{"tools": "Read, Grep, Glob, mcp__x"}, "read_file, grep, list_dir", true, "read-only"},
		"tools, MCP kept":     {"claude-code", map[string]any{"disallowedTools": "Bash, Task"}, "read_file, grep, list_dir, search_replace, write, web_search, todo_write", false, nil},
		"no tools":            {"claude-code", map[string]any{"tools": list()}, "todo_write", true, "read-only"},
		"no tools, MCP kept":  {"claude-code", map[string]any{"disallowedTools": "Read, Grep, Glob, Bash, Edit, Write, WebSearch, TodoWrite, AskUserQuestion, Task"}, "todo_write", false, nil},
		"only questions":      {"claude-code", map[string]any{"tools": "AskUserQuestion"}, "todo_write", true, "read-only"},
		"only MCP denied":     {"claude-code", claudeHook("mcp__.*"), all, true, nil},
		"only fetch denied":   {"claude-code", claudeHook("WebFetch"), all, false, nil},
		"named agents":        {"claude-code", map[string]any{"tools": "Read, Task(helper, plan)"}, "read_file, Agent(helper, plan-custom)", true, "read-only"},
		"any agent":           {"claude-code", map[string]any{"tools": "Read, Task"}, "read_file, Agent", true, "read-only"},
		"unknown agent only":  {"claude-code", map[string]any{"tools": "Read, Task(missing)"}, "read_file", true, "read-only"},
		"skipped agent":       {"claude-code", map[string]any{"tools": "Read, Task(helper, unsynced)"}, "read_file, Agent(helper)", true, "read-only"},
		"skipped agent only":  {"claude-code", map[string]any{"tools": "Read, Task(unsynced)"}, "read_file", true, "read-only"},
		"Pi names a skipped":  {"pi", map[string]any{"tools": "read, subagent", "allowedAgents": "unsynced, helper"}, "read_file, Agent(helper)", true, "read-only"},
		"edits, no shell":     {"claude-code", map[string]any{"tools": "Read, Edit"}, "read_file, search_replace", true, "read-write"},
		"shell, no edits":     {"claude-code", map[string]any{"tools": "Bash"}, "run_terminal_cmd", true, "execute"},
		"shell and edits":     {"claude-code", map[string]any{"tools": "Bash, Write"}, "run_terminal_cmd, write", true, nil},
		"Codex read-only":     {"codex", map[string]any{"sandbox_mode": "read-only"}, "read_file, grep, list_dir", true, "read-only"},
		"Copilot closed":      {"copilot", map[string]any{"tools": list("read")}, "todo_write", true, "read-only"},
		"unknown source":      {"something-new", map[string]any{"tools": "x"}, "todo_write", true, "read-only"},
		"approval mode alone": {"claude-code", map[string]any{"permissionMode": "acceptEdits"}, "", false, nil},
	} {
		t.Run(name, func(t *testing.T) {
			docs := Inventory{}
			for _, agent := range []string{"lead", "helper", "plan", "unsynced"} {
				metadata := map[string]any{"description": agent}
				if agent == "lead" {
					maps.Copy(metadata, test.metadata)
				}
				docs.AgentDocuments = append(docs.AgentDocuments, AgentDocument{Name: agent, Path: "agents/" + agent + ".md", Body: "Body\n", Metadata: metadata})
			}
			agents, err := RenderNamedTarget(docs, RenderOptions{SourceID: test.source, Label: test.source, Target: "grok", Hints: agentname.Hints{Skipped: []string{"unsynced"}}})
			if err != nil || len(agents) != 3 || agents[2].Name != "plan-custom" {
				t.Fatalf("%+v %v", agents, err)
			}
			doc, err := markdown.Parse([]byte(agents[0].Content))
			if err != nil {
				t.Fatal(err)
			}
			warnings := strings.Join(agents[0].Warnings, "\n")
			var tools []string
			items, limited := doc.Metadata["tools"].([]any)
			for _, item := range items {
				tools = append(tools, item.(string))
			}
			if limited != (test.tools != "") || strings.Join(tools, ", ") != test.tools || doc.Metadata["capabilityMode"] != test.mode || (doc.Metadata["mcpInheritance"] == "none") != test.noMCP {
				t.Fatalf("%v\n%s", doc.Metadata, warnings)
			}
			if limited != strings.Contains(warnings, GrokLimitWarning) || strings.Contains(warnings, " omp") {
				t.Fatal(warnings)
			}
			if !limited && len(doc.Metadata) != 2 {
				t.Fatal(doc.Metadata)
			}
		})
	}
}

// Grok's list_dir would give back what a denied `LS` or `ls` took away.
func TestDeniedListingRemovesGlobOnlyInGrok(t *testing.T) {
	lost := "listing folders, which `glob` also does in Grok Build, so the agent has no `glob` there"
	for _, test := range []struct {
		source   string
		metadata map[string]any
	}{
		{"claude-code", map[string]any{"disallowedTools": "LS"}},
		{"claude-code", map[string]any{"disallowedTools": "LS(secret/**)"}},
		{"claude-code", map[string]any{"disallowedTools": "L*"}},
		{"claude-code", map[string]any{"tools": "Read, Glob, LS", "disallowedTools": "LS"}},
		{"claude-code", claudeHook("LS")},
		{"claude-code", claudeHook("^LS$")},
		{"claude-code", claudeHook(`\p{Lu}S`)},
		{"pi", map[string]any{"excludeTools": "ls"}},
		{"pi", map[string]any{"tools": "read, find", "excludeTools": "ls"}},
	} {
		p := sourcePolicy(&grokTarget, test.source, test.metadata, testSpawns)
		allow, deny, _ := grokFields(t, p)
		if slices.Contains(allow, "list_dir") || !slices.Contains(deny, "list_dir") || !slices.Contains(allow, "read_file") || !strings.Contains(strings.Join(p.Warnings, "\n"), lost) {
			t.Errorf("%s %v: %v %v", test.source, test.metadata, allow, p.Warnings)
		}
		if omp := sourcePolicy(&ompTarget, test.source, test.metadata, testSpawns); !slices.Contains(omp.Allowed(), "glob") || strings.Contains(strings.Join(omp.Warnings, "\n"), "listing folders") {
			t.Errorf("omp changed for %s %v: %+v", test.source, test.metadata, omp)
		}
	}
	for _, metadata := range []map[string]any{{"tools": "Read, Glob"}, {"disallowedTools": "Bash"}} {
		if p := sourcePolicy(&grokTarget, "claude-code", metadata, testSpawns); !slices.Contains(p.Allowed(), "glob") {
			t.Errorf("%v: %+v", metadata, p)
		}
	}
	if p := sourcePolicy(&grokTarget, "claude-code", map[string]any{"tools": "Read", "disallowedTools": "LS"}, testSpawns); strings.Contains(strings.Join(p.Warnings, "\n"), "listing") {
		t.Errorf("warned about a loss that did not happen: %v", p.Warnings)
	}
}

func TestGrokAsSource(t *testing.T) {
	every := strings.Join(policyTools, " ")
	for i, test := range []struct {
		metadata map[string]any
		tools    string
		noMCP    bool
		warn     string
	}{
		{nil, every, false, ""},
		{map[string]any{"tools": "read_file, grep, list_dir, run_terminal_cmd"}, "read grep glob bash", false, ""},
		{map[string]any{"tools": list("Read", "Shell", "StrReplace", "Agent")}, "read bash edit task", false, ""},
		{map[string]any{"tools": list("read_file", "lsp", "made_up")}, "read", false, "cannot match `lsp`, `made_up`"},
		{map[string]any{"tools": list("read_file", "search_tool", "wait_tasks")}, "read", false, ""},
		{map[string]any{"tools": "read_file, Agent(helper)"}, "read task", false, ""},
		{map[string]any{"tools": list("lsp")}, "", false, "cannot match `lsp`"},
		{map[string]any{"tools": list()}, "", true, "`tools` cannot be translated safely"},
		{map[string]any{"tools": nil}, "", true, "`tools` cannot be translated safely"},
		{map[string]any{"tools": list("made_up")}, "", true, "`tools` cannot be translated safely"},
		{map[string]any{"tools": map[string]any{"read_file": true}}, "", true, "`tools` cannot be translated safely"},
		{map[string]any{"disallowedTools": "run_terminal_command, Write"}, "read grep glob edit web_search todo ask task", false, ""},
		{map[string]any{"disallowedTools": "Agent(helper)"}, "read grep glob bash edit write web_search todo ask", false, "removes the whole tool"},
		{map[string]any{"disallowedTools": "CallMcpTool"}, every, true, ""},
		{map[string]any{"disallowedTools": "github__delete"}, every, true, "may be MCP tools"},
		{map[string]any{"disallowedTools": 3}, "", true, "`disallowedTools` cannot be translated safely"},
		{map[string]any{"capabilityMode": "all", "mcpInheritance": "all"}, every, false, ""},
		{map[string]any{"capabilityMode": "read-only"}, "read grep glob web_search todo ask", true, "`capabilityMode` `read-only`"},
		{map[string]any{"capabilityMode": "read-write"}, "read grep glob edit write web_search todo ask", true, "`capabilityMode` `read-write`"},
		{map[string]any{"capabilityMode": "execute"}, "read grep glob bash web_search todo ask", true, "`capabilityMode` `execute`"},
		{map[string]any{"capabilityMode": "Read-Only"}, "", true, "`capabilityMode` cannot be translated safely"},
		{map[string]any{"capabilityMode": nil}, "", true, "`capabilityMode` cannot be translated safely"},
		{map[string]any{"mcpInheritance": "none"}, every, true, ""},
		{map[string]any{"mcpInheritance": map[string]any{"named": list("docs")}}, every, true, "`mcpInheritance` limits"},
		{map[string]any{"mcpInheritance": map[string]any{"other": list("docs")}}, "", true, "`mcpInheritance` cannot be translated safely"},
		{map[string]any{"mcpInheritance": "some"}, "", true, "`mcpInheritance` cannot be translated safely"},
		{map[string]any{"permissionMode": "plan"}, "read grep glob web_search todo ask", true, "allows no changes"},
		{map[string]any{"permissionMode": "odd"}, "", true, "`permissionMode` cannot be translated safely"},
		{map[string]any{"hooks": map[string]any{"preToolUse": list(map[string]any{"matcher": "Shell"})}}, "", true, "do not run"},
		// Older Cursor files.
		{map[string]any{"readonly": true}, "read grep glob", true, "`readonly` allows only reading"},
		{map[string]any{"readonly": false, "is_background": true}, every, false, ""},
		{map[string]any{"readonly": "true"}, "", true, "`readonly` cannot be translated safely"},
		{map[string]any{"readonly": nil}, "", true, "`readonly` cannot be translated safely"},
		{map[string]any{"mcpServers": map[string]any{"x": map[string]any{}}}, "", true, "`mcpServers` cannot be translated safely"},
		{map[string]any{"readonly": true, "tools": list("read_file", "Shell")}, "read", true, "`readonly` allows only reading"},
		{map[string]any{"readonly": true, "tools": list("read_file", "Shell", "search_replace", "Agent")}, "read", true, ""},
	} {
		for _, target := range []*PolicyTarget{&ompTarget, &testTarget} {
			p := sourcePolicy(target, "grok", test.metadata, testSpawns)
			if strings.Join(p.Allowed(), " ") != test.tools || p.NoMCP != test.noMCP || !strings.Contains(strings.Join(p.Warnings, "\n"), test.warn) {
				t.Errorf("%d %s %v: %+v", i, target.Name, test.metadata, p)
			}
		}
	}
}

// What hs writes for Grok must mean the same when it is read back.
func TestGrokRoundTrip(t *testing.T) {
	for _, p := range []Policy{
		{Restricted: true, Tools: []string{"read", "bash", "edit", "task"}, Spawns: []string{"helper"}},
		{Restricted: true, Tools: []string{"read", "grep"}, NoMCP: true},
		{NoMCP: true},
	} {
		allowed := slices.DeleteFunc(p.Allowed(), func(tool string) bool { return tool == "ask" })
		_, _, metadata := grokFields(t, p)
		back := sourcePolicy(&ompTarget, "grok", metadata, testSpawns)
		if !slices.Equal(back.Tools, allowed) || back.NoMCP != p.NoMCP || !reflect.DeepEqual(back.Spawns, p.Spawns) {
			t.Errorf("%+v came back as %+v", p, back)
		}
	}
	if text := fmt.Sprint(grokFields(t, closedPolicy(&grokTarget, "tools"))); !strings.Contains(text, "[todo_write]") {
		t.Fatal(text)
	}
}
