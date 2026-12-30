package mdsource

import (
	"slices"
	"strings"
	"testing"
)

// limitField is a field with values that can only take access away.
type limitField struct {
	name   string
	values []any
}

// Adding a limit must never give an agent more than it had without it,
// whatever the other fields say and whichever is read first.
func TestNoLimitWidensWhatAnotherRemoved(t *testing.T) {
	hooks := func(matcher string) any { return claudeHook(matcher)["hooks"] }
	for source, fields := range map[string][]limitField{
		"grok": {
			{"readonly", list(true, false, "odd")},
			{"tools", list(list("read_file", "Shell", "search_replace", "Agent"), "read_file, web_fetch, Agent(helper)", list("lsp"), list())},
			{"disallowedTools", list("run_terminal_cmd", "Agent, CallMcpTool", "web_fetch, list_dir", 3)},
			{"capabilityMode", list("all", "read-only", "read-write", "execute", "odd")},
			{"mcpInheritance", list("all", "none", map[string]any{"named": list("docs")}, "odd")},
			{"permissionMode", list("plan", "bypassPermissions")},
			{"mcpServers", list(map[string]any{})},
		},
		"claude-code": {
			{"tools", list("Read, Bash, WebFetch, Task(helper)", "Read, LS, Edit, Agent", "mcp__x")},
			{"disallowedTools", list("Bash", "WebFetch, LS", "Agent, mcp__x", "*", 3)},
			{"permissionMode", list("plan", "bypassPermissions", "odd")},
			{"hooks", list(hooks("Edit|LS"), hooks("WebFetch|mcp__x"), hooks(""), hooks(`(?=Read)`))},
		},
		// Pi's `tools` and `allowNestedSubagents: true` also grant delegation.
		"pi": {
			{"excludeTools", list("bash, ls", "subagent, web_search", "*", "x__y")},
			{"allowedAgents", list("helper", list(), 3)},
			{"maxSubagentDepth", list(int64(0), int64(2))},
			{"allowNestedSubagents", list(false)},
		},
		"codex": {
			{"sandbox_mode", list("read-only", "danger-full-access", "workspace-write")},
			{"approval_policy", list("never", "on-request")},
			{"web_search", list("live", "disabled")},
			{"tools", list(map[string]any{"web_search": true}, map[string]any{"web_search": false}, map[string]any{"x": false})},
			{"features", list(map[string]any{"apps": false}, map[string]any{"multi_agent": false})},
			{"agents", list(map[string]any{"enabled": false}, map[string]any{"max_depth": int64(1)})},
		},
		"copilot": {{"tools", list("*", list("read"))}, {"github", list(map[string]any{})}, {"hooks", list(hooks("x"))}},
		// Antigravity's `tools` and `inheritMcp: true` also grant access.
		"antigravity": {
			{"inheritMcp", list(false, "odd")},
			{"excludeDefaultComponents", list(true, "odd")},
			{"mcpServers", list(list("x"))},
			{"mcp_servers", list(map[string]any{"x": map[string]any{"tools": list("a")}})},
			{"disallowedTools", list("run_command")},
			{"kind", list("local")},
		},
		"devin-local": {{"allowed-tools", list(list("read"))}, {"max-nesting", list(int64(0), int64(2))}},
		"omp":         {{"tools", list("read")}, {"spawns", list("*", "helper", list(), 3)}, {"mcp", list("none")}},
	} {
		for _, target := range []*PolicyTarget{&ompTarget, &grokTarget, &antigravityTarget} {
			combinations := []map[string]any{{}}
			if source == "pi" {
				combinations = append(combinations, map[string]any{"tools": "read, bash, ls, subagent"}, map[string]any{"allowNestedSubagents": true})
			}
			if source == "antigravity" {
				for _, tools := range list("*", "read_file, run_command, invoke_subagent", list("search_web", "grep_search"), list("replace")) {
					combinations = append(combinations, map[string]any{"tools": tools}, map[string]any{"tools": tools, "inheritMcp": true})
				}
			}
			for _, field := range fields {
				for _, metadata := range slices.Clone(combinations) {
					for _, value := range field.values {
						if _, exists := metadata[field.name]; exists {
							continue
						}
						more := map[string]any{field.name: value}
						for key, value := range metadata {
							more[key] = value
						}
						combinations = append(combinations, more)
					}
				}
			}
			for _, metadata := range combinations {
				p := sourcePolicy(target, source, metadata, testSpawns)
				for _, field := range fields {
					if value, exists := metadata[field.name]; !exists || (source == "pi" || field.name == "inheritMcp") && value == true {
						continue
					}
					less := map[string]any{}
					for key, value := range metadata {
						if key != field.name {
							less[key] = value
						}
					}
					if !narrower(p, sourcePolicy(target, source, less, testSpawns)) {
						t.Fatalf("%s to %s: `%s` widens %v: %+v", source, target.Name, field.name, metadata, p)
					}
				}
			}
		}
	}
}

func narrower(p, than Policy) bool {
	allowed := than.Allowed()
	for _, tool := range p.Allowed() {
		if !slices.Contains(allowed, tool) {
			return false
		}
	}
	if slices.Contains(p.Allowed(), "task") && len(than.Spawns) > 0 && !slices.Equal(p.Spawns, than.Spawns) {
		return false
	}
	return (p.NoMCP || !than.NoMCP) && (p.FetchDenied || !than.FetchDenied)
}

// omp's own limits must reach Grok without a tool list.
func TestOmpLimitsWithoutToolsReachGrok(t *testing.T) {
	if p := sourcePolicy(&grokTarget, "omp", map[string]any{"mcp": "none"}, testSpawns); !p.NoMCP || len(p.Allowed()) != len(policyTools) {
		t.Errorf("%+v", p)
	}
	known := func(names []string) (assigned, unknown []string) {
		for _, name := range names {
			if name == "helper" || name == "explore" {
				assigned = append(assigned, map[string]string{"helper": "helper", "explore": "explore-custom"}[name])
			} else {
				unknown = append(unknown, name)
			}
		}
		return assigned, unknown
	}
	for i, test := range []struct {
		value  any
		agent  string // in Grok's `tools`; "" for no delegation
		warn   string
		closed bool
	}{
		{"*", "Agent", "", false},
		{list("helper", "explore"), "Agent(helper, explore-custom)", "", false},
		{"helper, explore", "Agent(helper, explore-custom)", "", false},
		{list("helper", "other"), "Agent(helper)", "cannot start `other`", false},
		{list(), "", "`spawns` names no agent", false},
		{"", "", "`spawns` names no agent", false},
		{nil, "", "`spawns` names no agent", false},
		{list("*"), "", "cannot start `*`", false},
		{list("other"), "", "cannot start `other`", false},
		{3, "", "`spawns` cannot be translated safely", true},
		{list("helper", 3), "", "`spawns` cannot be translated safely", true},
		{map[string]any{"helper": true}, "", "`spawns` cannot be translated safely", true},
		{true, "", "`spawns` cannot be translated safely", true},
	} {
		p := sourcePolicy(&grokTarget, "omp", map[string]any{"spawns": test.value}, known)
		allow, deny, _ := grokFields(t, p)
		agent := ""
		for _, name := range allow {
			if strings.HasPrefix(name, "Agent") {
				agent = name
			}
		}
		if test.value == "*" { // no limit at all
			if p.Limited() || len(p.Warnings) != 0 {
				t.Errorf("%d: %+v", i, p)
			}
			continue
		}
		if agent != test.agent || slices.Contains(deny, "Agent") != (test.agent == "") || !strings.Contains(strings.Join(p.Warnings, "\n"), test.warn) || test.closed != (len(p.Allowed()) == 0) || !test.closed && !slices.Contains(allow, "write") {
			t.Errorf("%d: %v %v %+v", i, allow, deny, p)
		}
	}
}
