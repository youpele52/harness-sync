package mdsource

import (
	"runtime"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/markdown"
)

func museFields(t *testing.T, description string, p *Policy) map[string]any {
	t.Helper()
	front := PolicyTargetFor("muse").Render("lead", description, p)
	doc, err := markdown.Parse([]byte(front + "\nBody\n"))
	if err != nil {
		t.Fatal(err)
	}
	return doc.Metadata
}

func TestMuseToolLists(t *testing.T) {
	shell := "bash bash_input"
	if runtime.GOOS == "windows" {
		shell = "powershell powershell_input"
	}
	direct := "read_file search " + shell + " edit_file write_file web_search"
	all := strings.Fields(direct + " web_fetch")
	for _, tc := range []struct {
		source string
		fields map[string]any
		allow  string
		warn   string
	}{
		{"claude-code", map[string]any{"tools": "Read, Grep, Glob"}, "read_file search", "cannot disable delegation"},
		{"claude-code", map[string]any{"tools": "Read, Grep"}, "read_file", "cannot match `grep`"},
		{"claude-code", map[string]any{"disallowedTools": "Glob"}, "read_file " + shell + " edit_file write_file web_search", "filename search"},
		{"claude-code", map[string]any{"disallowedTools": "Grep"}, "read_file " + shell + " edit_file write_file web_search", "content search"},
		{"claude-code", map[string]any{"tools": "Read, Agent(helper)"}, "read_file", "cannot limit delegation to `helper`"},
		{"claude-code", map[string]any{"tools": "Read, Agent"}, "read_file", ""},
		{"claude-code", map[string]any{"tools": "Glob"}, "", "cannot match `glob`"},
		{"claude-code", map[string]any{"tools": "WebFetch, WebSearch"}, "web_search", "`WebFetch`"},
		{"claude-code", claudeHook("WebFetch"), direct, "cannot fetch pages"},
		{"claude-code", claudeHook("mcp__.*"), direct + " web_fetch", "no MCP servers"},
		{"claude-code", map[string]any{"disallowedTools": "Bash"}, "read_file search edit_file write_file web_search", "without MCP tools"},
		{"pi", map[string]any{"tools": "read, subagent", "maxSubagentDepth": int64(2)}, "read_file", "`maxSubagentDepth` limit"},
		{"pi", map[string]any{"tools": "read, subagent", "allowedAgents": "helper"}, "read_file", "cannot limit delegation to `helper`"},
		{"codex", map[string]any{"sandbox_mode": "read-only"}, "read_file search", "cannot disable delegation"},
		{"copilot", map[string]any{"tools": list("read")}, "", "cannot disable delegation"},
		{"devin-local", map[string]any{"max-nesting": int64(0)}, direct, "cannot disable delegation"},
		{"omp", map[string]any{"spawns": "helper"}, direct, "cannot limit delegation to `helper`"},
		{"grok", map[string]any{"tools": list("run_terminal_cmd")}, shell, "without MCP tools"},
		{"antigravity", map[string]any{"tools": list("read_file", "edit_file"), "inheritMcp": true}, "read_file edit_file", "without MCP tools"},
	} {
		t.Run(tc.source+" "+tc.warn, func(t *testing.T) {
			p := sourcePolicy(&museTarget, tc.source, tc.fields, testSpawns)
			fields := museFields(t, "Lead", &p)
			if len(fields) != 4 || fields["name"] != "lead" || fields["description"] != "Lead" {
				t.Fatal(fields)
			}
			allowed, ok := toolNames(fields["tools"])
			denied, valid := toolNames(fields["disallowedTools"])
			if !ok || !valid || fields["tools"] == nil || fields["disallowedTools"] == nil || strings.Join(allowed, " ") != tc.allow {
				t.Fatal(fields)
			}
			wantDenied := slices.DeleteFunc(slices.Clone(all), func(name string) bool { return slices.Contains(allowed, name) })
			if !slices.Equal(denied, wantDenied) {
				t.Fatal(fields)
			}
			warnings := strings.Join(p.AgentWarnings("lead"), "\n")
			if !strings.Contains(warnings, tc.warn) || tc.warn == "" && warnings != "" || strings.Contains(warnings, "without MCP tools") == p.NoMCP {
				t.Fatal(warnings)
			}
			if strings.Contains(tc.warn, "delegation") && !strings.Contains(warnings, "agent `lead`: Muse Code cannot") || strings.Contains(tc.warn, "helper") && !slices.Equal(p.Spawns, []string{"helper"}) {
				t.Fatal(p)
			}
		})
	}
}

func TestMuseDelegationWarnings(t *testing.T) {
	unmatched := func(names []string) (assigned, unknown []string) { return nil, names }
	for _, tc := range []struct {
		source string
		fields map[string]any
		named  bool
	}{
		{"omp", map[string]any{"spawns": "general-purpose"}, true},
		{"omp", map[string]any{"spawns": list()}, false},
		{"pi", map[string]any{"tools": "read, subagent", "allowedAgents": "general-purpose"}, true},
		{"pi", map[string]any{"tools": "subagent", "allowNestedSubagents": false}, false},
		{"pi", map[string]any{"maxSubagentDepth": int64(0)}, false},
		{"claude-code", map[string]any{"tools": "Agent(general-purpose)"}, true},
		{"claude-code", map[string]any{"permissionMode": "plan"}, false},
		{"claude-code", map[string]any{"disallowedTools": "Task(general-purpose)"}, false},
		{"grok", map[string]any{"disallowedTools": "Agent(general-purpose)"}, false},
		{"grok", map[string]any{"tools": "Agent(general-purpose)"}, true},
		{"devin-local", map[string]any{"max-nesting": int64(0)}, false},
	} {
		p := sourcePolicy(&museTarget, tc.source, tc.fields, unmatched)
		museFields(t, "Lead", &p)
		text := strings.Join(p.Warnings, "\n")
		if !strings.Contains(text, "cannot disable delegation") || strings.Contains(text, "cannot start") || strings.Contains(text, "`task`") ||
			strings.Contains(text, "removes the whole tool") || strings.Contains(text, "no synced agent matches `general-purpose`") != tc.named {
			t.Errorf("%s %v: %s", tc.source, tc.fields, text)
		}
	}
}

func TestMuseFetchOnlyDenial(t *testing.T) {
	fields := museFields(t, "Lead", &Policy{FetchDenied: true})
	allowed, ok := toolNames(fields["tools"])
	denied, valid := toolNames(fields["disallowedTools"])
	if !ok || !valid || !slices.Contains(allowed, "web_search") || slices.Contains(allowed, "web_fetch") || !slices.Equal(denied, []string{"web_fetch"}) {
		t.Fatal(fields)
	}
}

func TestMuseShellToolNames(t *testing.T) {
	for os, want := range map[string]string{"windows": "powershell powershell_input", "linux": "bash bash_input", "darwin": "bash bash_input"} {
		var shell []string
		for _, entry := range museTools(os) {
			if entry.tool == "bash" {
				shell = append(shell, entry.name)
			}
		}
		if strings.Join(shell, " ") != want {
			t.Errorf("%s: %v", os, shell)
		}
	}
}

func TestMuseDescriptionBoundaryAndUnrestrictedTools(t *testing.T) {
	prefix := strings.Repeat("é", 2047)
	for _, suffix := range []string{"é", "界", "éx"} {
		p := Policy{}
		fields := museFields(t, prefix+suffix, &p)
		want := prefix + "é"
		if suffix == "界" {
			want = prefix
		}
		if len(fields) != 2 || fields["description"] != want || strings.Contains(strings.Join(p.Warnings, " "), "4,096") != (suffix != "é") {
			t.Errorf("suffix %q: fields %v, warnings %v", suffix, fields, p.Warnings)
		}
	}
}

func TestMuseSearchAllowlist(t *testing.T) {
	fields := map[string]any{"tools": list("search")}
	p := sourcePolicy(&ompTarget, "muse", fields, testSpawns)
	if front := ompTarget.Render("lead", "Lead", &p); !strings.Contains(front, "tools: [grep, glob]\n") {
		t.Fatal(front)
	}
	p = sourcePolicy(&grokTarget, "muse", fields, testSpawns)
	if !slices.Equal(p.Tools, []string{"grep"}) || !strings.Contains(strings.Join(p.Warnings, "\n"), "listing folders") {
		t.Fatalf("Grok's list_dir would grant folder listings: %+v", p)
	}
}

func TestMuseSource(t *testing.T) {
	for _, tc := range []struct {
		fields map[string]any
		tools  string
		noMCP  bool
		fetch  bool
		warn   string
	}{
		{map[string]any{"model": "model", "effort": "high"}, strings.Join(policyTools, " "), false, false, ""},
		{map[string]any{"tools": list()}, "", true, true, "delegation"},
		{map[string]any{"tools": list("read_file", "search", "edit_file", "write_file", "web_search", "web_fetch", "bash", "bash_input"), "disallowedTools": list("write_file", "bash_input", "search")}, "read edit web_search", true, false, "`bash_input`"},
		{map[string]any{"tools": list("powershell", "powershell_input", "mcp__x__lookup")}, "bash", true, true, "`mcp__x__lookup`"},
		{map[string]any{"tools": list("bash_input")}, "", true, true, "alone"},
		{map[string]any{"tools": list("read_file", "bad")}, "read", true, true, "`bad`"},
		{map[string]any{"disallowedTools": list("mcp__x__lookup", "read_file", "web_fetch")}, "grep glob bash edit write web_search todo ask", true, true, "MCP servers"},
		{map[string]any{"disallowedTools": list("powershell")}, "read grep glob edit write web_search todo ask", false, false, "helpers"},
		{map[string]any{"disallowedTools": list("search")}, "read bash edit write web_search todo ask", false, false, "helpers"},
		{map[string]any{"disallowedTools": list("unknown")}, "", true, true, "cannot be translated safely"},
		{map[string]any{"tools": "read_file"}, "", true, true, "cannot be translated safely"},
		{map[string]any{"tools": list(true)}, "", true, true, "cannot be translated safely"},
		{map[string]any{"permission": "deny"}, "", true, true, "cannot be translated safely"},
	} {
		for _, target := range []*PolicyTarget{&ompTarget, &antigravityTarget, &grokTarget} {
			p := sourcePolicy(target, "muse", tc.fields, testSpawns)
			if strings.Join(p.Allowed(), " ") != tc.tools || p.NoMCP != tc.noMCP || p.FetchDenied != tc.fetch || !strings.Contains(strings.Join(p.Warnings, " "), tc.warn) {
				t.Errorf("%s %v: %+v", target.Name, tc.fields, p)
			}
		}
	}
}
