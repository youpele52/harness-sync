package mdsource

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// testTarget follows the rules for a harness whose `read` only reads files.
var testTarget = PolicyTarget{Name: "Test"}

const fetchWarning = AccessReduced + "the source limits web fetching, so the agent cannot fetch pages there"

func testSpawns(names []string) (assigned, unknown []string) { return names, nil }

func claudeHook(matcher string) map[string]any {
	return map[string]any{"hooks": map[string]any{"PreToolUse": []any{map[string]any{"matcher": matcher}}}}
}

func list(items ...any) []any { return items }

func TestWebFetchLimitsReachEveryTarget(t *testing.T) {
	const noSearch = "read grep glob bash edit write todo ask task"
	every := strings.Join(policyTools, " ")
	for _, test := range []struct {
		name, source string
		metadata     map[string]any
		tools        string // for a target whose read cannot fetch
		noMCP, open  bool   // open: omp writes no tool limit
	}{
		{"hook", "claude-code", claudeHook("WebFetch"), every, false, true},
		{"hook pattern", "claude-code", claudeHook("^WebFetch$"), every, false, true},
		{"hook for fetch and MCP", "claude-code", claudeHook("WebFetch|mcp__github"), every, true, true},
		{"hook pattern for fetch and MCP", "claude-code", claudeHook("^(WebFetch|mcp__.*)$"), every, true, true},
		{"denied", "claude-code", map[string]any{"disallowedTools": "WebFetch"}, every, false, false},
		{"denied in part", "claude-code", map[string]any{"disallowedTools": "WebFetch(domain:example.com)"}, every, false, false},
		{"denied by wildcard", "claude-code", map[string]any{"disallowedTools": list("WebF*")}, every, false, false},
		{"search denied", "claude-code", map[string]any{"disallowedTools": "WebSearch"}, noSearch, false, false},
		{"search off", "codex", map[string]any{"web_search": "disabled"}, noSearch, false, false},
		{"search cached", "codex", map[string]any{"web_search": "cached"}, noSearch, false, false},
		{"search tool off", "codex", map[string]any{"tools": map[string]any{"web_search": false}}, noSearch, false, false},
		{"search tool limited", "codex", map[string]any{"tools": map[string]any{"web_search": map[string]any{"allowed_domains": list("example.com")}}}, noSearch, false, false},
		{"search feature off", "codex", map[string]any{"features": map[string]any{"web_search": false}}, noSearch, false, false},
		{"cached search feature off", "codex", map[string]any{"features": map[string]any{"web_search_cached": false}}, noSearch, false, false},
		{"search request feature off", "codex", map[string]any{"features": map[string]any{"web_search_request": false}}, noSearch, false, false},
		{"web_search excluded", "pi", map[string]any{"excludeTools": "web_search"}, "read grep glob bash edit write", false, false},
		{"fetch_content excluded", "pi", map[string]any{"excludeTools": "fetch_content"}, "read grep glob bash edit write", false, false},
		{"web_fetch excluded", "pi", map[string]any{"excludeTools": "web_fetch"}, "read grep glob bash edit write", false, false},
		{"webfetch excluded", "pi", map[string]any{"excludeTools": "webfetch"}, "read grep glob bash edit write", false, false},
		{"tool limit", "copilot", map[string]any{"tools": list("fetch")}, "", true, false},
		{"tool limit", "devin-local", map[string]any{"allowed-tools": list("read")}, "", true, false},
		{"tool limit", "grok", map[string]any{"tools": list("read")}, "", true, false},
		{"old tool names", "antigravity", map[string]any{"tools": list("web_fetch", "replace")}, "", true, false},
	} {
		t.Run(test.source+" "+test.name, func(t *testing.T) {
			p := sourcePolicy(&testTarget, test.source, test.metadata, testSpawns)
			if !p.FetchDenied || !p.Restricted || strings.Join(p.Tools, " ") != test.tools || p.NoMCP != test.noMCP {
				t.Fatalf("%+v", p)
			}
			if test.tools != "" && !slices.Contains(p.Warnings, fetchWarning) {
				t.Fatal("no fetch warning", p.Warnings)
			}
			if strings.Contains(strings.Join(p.Warnings, "\n"), "omp") {
				t.Fatal("names another harness", p.Warnings)
			}
			omp := sourcePolicy(&ompTarget, test.source, test.metadata, testSpawns)
			if !omp.FetchDenied || omp.Restricted == test.open || omp.NoMCP != test.noMCP || slices.Contains(omp.Warnings, fetchWarning) {
				t.Fatalf("omp: %+v", omp)
			}
			if test.tools != "" && !slices.Contains(omp.Warnings, OmpURLWarning) {
				t.Fatal("omp: no URL notice", omp.Warnings)
			}
		})
	}
}

func TestUnclearHookCountsAsAFetchLimit(t *testing.T) {
	hook := claudeHook(`Web\p{L}+`)
	if p := sourcePolicy(&testTarget, "claude-code", hook, testSpawns); !p.FetchDenied || !slices.Contains(p.Warnings, fetchWarning) {
		t.Fatalf("%+v", p)
	}
	if p := sourcePolicy(&ompTarget, "claude-code", hook, testSpawns); !p.FetchDenied || slices.Contains(p.Warnings, OmpURLWarning) {
		t.Fatalf("%+v", p)
	}
}

func TestDeniedMCPAloneAllowsEveryTool(t *testing.T) {
	for _, target := range []*PolicyTarget{&testTarget, &ompTarget} {
		p := sourcePolicy(target, "claude-code", claudeHook("mcp__.*"), testSpawns)
		if p.Restricted || !p.NoMCP || p.FetchDenied || len(p.Tools) != 0 || !slices.Equal(p.Allowed(), policyTools) {
			t.Fatalf("%s: %+v", target.Name, p)
		}
	}
	if p := closedPolicy(&testTarget, "tools"); len(p.Allowed()) != 0 {
		t.Fatalf("%+v", p)
	}
	// Changing the result must not change the shared list.
	(Policy{}).Allowed()[0] = "changed"
	if policyTools[0] != "read" {
		t.Fatal(policyTools)
	}
}

func TestListedToolsThatATargetLacksAreNamed(t *testing.T) {
	for _, test := range []struct {
		target       *PolicyTarget
		source, want string
		metadata     map[string]any
	}{
		{&antigravityTarget, "claude-code", "`TodoWrite`, `TodoRead`, `AskUserQuestion`", map[string]any{"tools": "Read, AskUserQuestion, TodoWrite, TodoRead"}},
		{&antigravityTarget, "claude-code", "`AskUserQuestion`", map[string]any{"tools": "Read, TodoWrite, AskUserQuestion", "disallowedTools": "TodoWrite"}},
		{&antigravityTarget, "claude-code", "`WebFetch`, `TodoWrite`", map[string]any{"tools": "Read, TodoWrite, WebFetch"}},
		{&antigravityTarget, "grok", "`todo_write`", map[string]any{"tools": []any{"read_file", "todo_write"}}},
		{&antigravityTarget, "grok", "`todo_write`, `AskQuestion`", map[string]any{"tools": []any{"read_file", "todo_write", "AskQuestion"}}},
		{&antigravityTarget, "grok", "`AskQuestion`", map[string]any{"tools": list("read_file", "todo_write", "AskQuestion"), "disallowedTools": "TODO_WRITE"}},
		{&museTarget, "grok", "", map[string]any{"tools": list("read_file", "todo_write", "web_fetch"), "disallowedTools": "todo_write, web_fetch"}},
		{&museTarget, "claude-code", "", map[string]any{"tools": "Read, WebFetch", "disallowedTools": "WebFetch"}},
		{&grokTarget, "claude-code", "`AskUserQuestion`", map[string]any{"tools": "Read, AskUserQuestion, TodoWrite"}},
		{&antigravityTarget, "pi", "`todo`", map[string]any{"tools": "read, todo"}},
		{&grokTarget, "antigravity", "`ask_user`, `write_todos`", map[string]any{"tools": []any{"read_file", "ask_user", "write_todos"}, "inheritMcp": true}},
		{&grokTarget, "claude-code", "", map[string]any{"tools": "Read, TodoWrite"}},
		{&antigravityTarget, "claude-code", "", nil},
		{&antigravityTarget, "claude-code", "", map[string]any{"tools": "*"}},
		{&antigravityTarget, "claude-code", "", map[string]any{"disallowedTools": "Bash"}},
		{&ompTarget, "claude-code", "", map[string]any{"tools": "Read, AskUserQuestion, TodoWrite"}},
	} {
		p := sourcePolicy(test.target, test.source, test.metadata, testSpawns)
		want := AccessReduced + test.target.Name + " cannot match " + test.want + ", so they were left out"
		if text := strings.Join(p.Warnings, "\n"); test.want == "" && strings.Contains(text, "cannot match") || test.want != "" && !slices.Contains(p.Warnings, want) {
			t.Errorf("%s %s %v: %s", test.target.Name, test.source, test.metadata, text)
		}
	}
}

func TestReadStandsInForOtherToolsOnlyInOmp(t *testing.T) {
	for _, test := range []struct {
		source, tool string
		metadata     map[string]any
	}{
		{"claude-code", "WebFetch", map[string]any{"tools": "Read, WebFetch"}},
		{"claude-code", "LS", map[string]any{"tools": "Read, LS"}},
		{"claude-code", "NotebookRead", map[string]any{"tools": "Read, NotebookRead"}},
		{"claude-code", "Skill", map[string]any{"tools": "Read, Skill"}},
		{"pi", "ls", map[string]any{"tools": "read, ls"}},
	} {
		p := sourcePolicy(&testTarget, test.source, test.metadata, testSpawns)
		if want := AccessReduced + "Test cannot match `" + test.tool + "`, so they were left out"; !slices.Contains(p.Warnings, want) || strings.Join(p.Tools, " ") != "read" {
			t.Errorf("%s: %+v", test.tool, p)
		}
		if p = sourcePolicy(&ompTarget, test.source, test.metadata, testSpawns); len(p.Warnings) != 0 || strings.Join(p.Tools, " ") != "read" {
			t.Errorf("omp %s: %+v", test.tool, p)
		}
	}
}

func TestDepthLimitsAreReportedPerTarget(t *testing.T) {
	for source, metadata := range map[string]map[string]any{
		"pi":          {"tools": "read, subagent", "maxSubagentDepth": json.Number("2")},
		"devin-local": {"max-nesting": json.Number("2")},
		"codex":       {"agents": map[string]any{"max_depth": int64(2)}},
	} {
		for target, want := range map[*PolicyTarget]string{&testTarget: "limit is not carried over to Test", &ompTarget: "omp's `task.maxRecursionDepth` setting replaces"} {
			if p := sourcePolicy(target, source, metadata, testSpawns); len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], want) {
				t.Errorf("%s in %s: %+v", source, target.Name, p)
			}
		}
	}
}

func TestGrantedFetchSurvivesASearchDenial(t *testing.T) {
	for _, target := range []*PolicyTarget{&testTarget, &ompTarget} {
		p := sourcePolicy(target, "claude-code", map[string]any{"tools": "WebFetch, Read", "disallowedTools": "WebSearch"}, testSpawns)
		if p.FetchDenied || strings.Join(p.Tools, " ") != "read" || slices.Contains(p.Warnings, fetchWarning) || slices.Contains(p.Warnings, OmpURLWarning) {
			t.Errorf("%s: %+v", target.Name, p)
		}
		if p = sourcePolicy(target, "claude-code", map[string]any{"tools": "WebFetch, Read", "disallowedTools": "WebFetch"}, testSpawns); !p.FetchDenied {
			t.Errorf("%s: %+v", target.Name, p)
		}
	}
}
