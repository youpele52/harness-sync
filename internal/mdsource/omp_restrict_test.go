package mdsource

import (
	"encoding/json"
	"strings"
	"testing"
)

type restriction struct {
	name string
	meta map[string]any
	want string
	warn string
}

func checkRestrictions(t *testing.T, source string, cases []restriction) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, warnings := ompAgent(t, source, tc.meta, "helper")
			if got != tc.want || !strings.Contains(warnings, tc.warn) {
				t.Fatalf("got %q\nwant %q\nwarnings %s", got, tc.want, warnings)
			}
		})
	}
}

const (
	safeTools = "tools: [read, grep, glob, web_search, todo, ask]\n"
	safe      = safeTools + noMCP
	noBash    = "tools: [read, grep, glob, edit, write, web_search, todo, ask, task]\n"
	noTask    = "tools: [read, grep, glob, bash, edit, write, web_search, todo, ask]\n"
	noWeb     = "tools: [read, grep, glob, bash, edit, write, todo, ask, task]\n"
)

func TestOmpClaudePermissionMode(t *testing.T) {
	checkRestrictions(t, "claude-code", []restriction{
		{"plan", map[string]any{"permissionMode": "plan"}, safe, "access reduced"},
		{"dontAsk", map[string]any{"permissionMode": "dontAsk"}, safe, "access reduced"},
		{"plan with tools", map[string]any{"permissionMode": "plan", "tools": "Read, Bash, Edit, Task"}, "tools: [read]\n" + noMCP, "`plan`"},
		{"plan with denial", map[string]any{"permissionMode": "plan", "disallowedTools": "Read"}, "tools: [grep, glob, web_search, todo, ask]\n" + noMCP, "`plan`"},
		{"default", map[string]any{"permissionMode": "default"}, "", "only changes prompts"},
		{"manual alias", map[string]any{"permissionMode": "manual"}, "", "only changes prompts"},
		{"acceptEdits", map[string]any{"permissionMode": "acceptEdits", "tools": "Read, Edit"}, "tools: [read, edit]\n" + noMCP, "only changes prompts"},
		{"auto", map[string]any{"permissionMode": "auto"}, "", "only changes prompts"},
		{"bypassPermissions", map[string]any{"permissionMode": "bypassPermissions"}, "", "only changes prompts"},
		{"unknown", map[string]any{"permissionMode": "readOnly"}, closed, "`permissionMode` cannot be translated"},
		{"wrong case", map[string]any{"permissionMode": "Plan"}, closed, "`permissionMode`"},
		{"malformed", map[string]any{"permissionMode": []any{"plan"}}, closed, "`permissionMode`"},
	})
}

func TestOmpClaudeDeniedWildcards(t *testing.T) {
	deny := func(value any) map[string]any { return map[string]any{"disallowedTools": value} }
	checkRestrictions(t, "claude-code", []restriction{
		{"edit", deny("Edit*"), "tools: [read, grep, glob, bash, write, web_search, todo, ask, task]\n", ""},
		{"web", deny("Web*"), noWeb, urlNotice},
		{"mcp", deny("mcp*"), "tools: [" + direct + "]\n" + noMCP, ""},
		{"mcp all", deny("mcp__*"), "tools: [" + direct + "]\n" + noMCP, ""},
		{"suffix", deny("*Edit"), "tools: [read, grep, glob, bash, write, web_search, todo, ask, task]\n" + noMCP, ""},
		{"from list", map[string]any{"tools": "Read, Bash", "disallowedTools": "B*"}, "tools: [read]\n" + noMCP, ""},
		{"alternation", deny("Edit|Write"), closed, "`disallowedTools` cannot be translated"},
		{"regex", deny("Ba.*"), closed, "`disallowedTools`"},
		{"class", deny("[EW]*"), closed, "`disallowedTools`"},
		{"notebook edit", deny("NotebookEdit"), "tools: [read, grep, glob, bash, write, web_search, todo, ask, task]\n", ""},
		{"other shell", deny("PowerShell"), noBash, ""},
	})
}

func TestOmpClaudeHooks(t *testing.T) {
	command := []any{map[string]any{"type": "command", "command": "./guard.sh"}}
	hook := func(matcher any) map[string]any {
		entry := map[string]any{"hooks": command}
		if matcher != nil {
			entry["matcher"] = matcher
		}
		return map[string]any{"hooks": map[string]any{"PreToolUse": []any{entry}}}
	}
	checkRestrictions(t, "claude-code", []restriction{
		{"bash", hook("Bash"), noBash, "`PreToolUse` hook for `Bash`"},
		{"list", hook("Edit|Write, Task"), "tools: [read, grep, glob, bash, web_search, todo, ask]\n", "`Edit|Write, Task`"},
		{"read", hook("Read"), "tools: [grep, glob, bash, edit, write, web_search, todo, ask, task]\n", "`Read`"},
		{"monitor", hook("Monitor"), noBash, "`Monitor`"},
		{"web fetch", hook("WebFetch"), "", urlNotice},
		{"mcp", hook("mcp__github__write"), noMCP, "`mcp__github__write`"},
		{"absent", hook(nil), closed, "access reduced"},
		{"star", hook("*"), closed, "access reduced"},
		{"empty", hook(""), closed, "access reduced"},
		{"any", hook(".*"), closed, "access reduced"},
		{"any one", hook(".+"), closed, "access reduced"},
		{"any anchored", hook("^.*$"), closed, "access reduced"},
		{"any with tools", map[string]any{"tools": "Read, Bash", "hooks": hook("*")["hooks"]}, closed, "access reduced"},
		{"regex", hook("^(Bash|Edit)$"), "tools: [read, grep, glob, write, web_search, todo, ask, task]\n", "`bash`, `edit`"},
		{"regex bash", hook("^Bash$"), noBash, "access reduced"},
		{"regex read", hook("^Read$"), "tools: [grep, glob, bash, edit, write, web_search, todo, ask, task]\n", "access reduced"},
		{"regex mcp", hook("mcp__github__.*"), noMCP, "`mcp__github__.*`"},
		{"regex mcp anchored", hook("^mcp__"), noMCP, "access reduced"},
		{"regex part of mcp prefix", hook("^mc?p_+"), noMCP, "access reduced"},
		{"regex unanchored", hook("Bash.*"), noBash + noMCP, "access reduced"},
		{"regex end only", hook("Bash$"), noBash + noMCP, "access reduced"},
		{"regex half anchored", hook("^Bash$|Write$"), "tools: [read, grep, glob, edit, web_search, ask, task]\n" + noMCP, "access reduced"},
		{"regex multi edit", hook("^Multi.*"), "tools: [read, grep, glob, bash, write, web_search, todo, ask, task]\n", "access reduced"},
		{"regex notebook", hook("^Notebook.*"), "tools: [read, grep, glob, bash, write, web_search, todo, ask, task]\n", "access reduced"},
		{"regex agent", hook("^Agent$"), noTask, "access reduced"},
		{"regex task", hook("^Task$"), noTask, "access reduced"},
		{"regex web fetch", hook("^WebFetch$"), "", urlNotice},
		{"regex not lower case", hook("^[^a-z]"), "tools: []\n", "access reduced"},
		{"regex not upper case", hook("^[^A-Z]"), noMCP, "access reduced"},
		{"regex end", hook("$"), closed, "access reduced"},
		{"regex no known tool", hook("^Custom.+$"), "", ""},
		{"lookahead", hook("^(?!Read)"), "tools: [grep, glob, web_search, todo, ask]\n" + noMCP, "access reduced"},
		{"meaning differs in Go", hook(`\Agent`), safe, "access reduced"},
		{"does not compile", hook("(Bash"), safe, "access reduced"},
		{"malformed matcher", hook([]any{"Bash"}), closed, "access reduced"},
		{"malformed event", map[string]any{"hooks": map[string]any{"PreToolUse": "x"}}, closed, "access reduced"},
		{"malformed hooks", map[string]any{"hooks": "x"}, closed, "access reduced"},
		{"with tools", map[string]any{"tools": "Read, Bash", "hooks": hook("Bash")["hooks"]}, "tools: [read]\n" + noMCP, "`Bash`"},
		{"other event", map[string]any{"hooks": map[string]any{"PostToolUse": []any{map[string]any{"hooks": command}}}}, "", ""},
		{"no commands", map[string]any{"hooks": map[string]any{"PreToolUse": []any{}}}, "", ""},
	})
}

func TestClaudeHookToolsCoverEveryGuardedTool(t *testing.T) {
	names := map[string]bool{}
	for _, name := range claudeHookTools {
		names[strings.ToLower(name)] = true
	}
	for name := range claudeGuarded {
		if !names[name] {
			t.Errorf("hooks are not matched against %s", name)
		}
	}
}

func TestOmpCodexRestrictions(t *testing.T) {
	server := func(fields map[string]any) map[string]any {
		return map[string]any{"mcp_servers": map[string]any{"github": fields}}
	}
	checkRestrictions(t, "codex", []restriction{
		{"permissions read-only", map[string]any{"default_permissions": ":read-only"}, readOnly, "access reduced"},
		{"permissions full", map[string]any{"default_permissions": ":danger-full-access"}, "", ""},
		{"permissions workspace", map[string]any{"default_permissions": ":workspace"}, closed, "`default_permissions`"},
		{"permissions custom", map[string]any{"default_permissions": "mine", "permissions": map[string]any{"mine": map[string]any{}}}, closed, "`default_permissions`, `permissions`"},
		{"approval never", map[string]any{"approval_policy": "never"}, "", ""},
		{"approval untrusted", map[string]any{"approval_policy": "untrusted"}, safe, "`approval_policy`"},
		{"approval on-request", map[string]any{"approval_policy": "on-request"}, safe, "`approval_policy`"},
		{"approval granular", map[string]any{"approval_policy": map[string]any{"granular": map[string]any{"rules": true}}}, safe, "`approval_policy`"},
		{"approval unknown", map[string]any{"approval_policy": "sometimes"}, closed, "`approval_policy`"},
		{"approval with sandbox", map[string]any{"approval_policy": "on-request", "sandbox_mode": "read-only"}, readOnly, ""},
		{"web disabled", map[string]any{"web_search": "disabled"}, noWeb, urlNotice},
		{"web cached", map[string]any{"web_search": "cached"}, noWeb, urlNotice},
		{"web false", map[string]any{"web_search": false}, noWeb, urlNotice},
		{"web live", map[string]any{"web_search": "live"}, "", ""},
		{"web tool off", map[string]any{"tools": map[string]any{"web_search": false}}, noWeb, urlNotice},
		{"web tool on", map[string]any{"tools": map[string]any{"web_search": true}}, "", ""},
		{"web tool domains", map[string]any{"tools": map[string]any{"web_search": map[string]any{"allowed_domains": []any{"example.com"}}}}, noWeb, urlNotice},
		{"web tool size", map[string]any{"tools": map[string]any{"web_search": map[string]any{"context_size": "low"}}}, "", ""},
		{"other tool off", map[string]any{"tools": map[string]any{"mystery": false}}, closed, "`tools`"},
		{"server off", server(map[string]any{"enabled": false}), noMCP, "`mcp_servers`"},
		{"server off as text", server(map[string]any{"enabled": "false"}), noMCP, "`mcp_servers`"},
		{"server allowlist", server(map[string]any{"enabled_tools": []any{"read"}}), noMCP, "`mcp_servers`"},
		{"server denylist", server(map[string]any{"disabled_tools": []any{"write"}}), noMCP, "`mcp_servers`"},
		{"server prompts", server(map[string]any{"default_tools_approval_mode": "prompt"}), noMCP, "`mcp_servers`"},
		{"server per tool", server(map[string]any{"tools": map[string]any{"write": map[string]any{"approval_mode": "prompt"}}}), noMCP, "`mcp_servers`"},
		{"server malformed", map[string]any{"mcp_servers": false}, noMCP, "`mcp_servers`"},
		{"server definition", server(map[string]any{"command": "x", "enabled": true}), "", ""},
		{"apps off", map[string]any{"apps": map[string]any{"_default": map[string]any{"enabled": false}}}, noMCP, "`apps`"},
		{"agents off", map[string]any{"agents": map[string]any{"enabled": false}}, noTask, "`agents`"},
		{"depth zero", map[string]any{"agents": map[string]any{"max_depth": int64(0)}}, noTask, "access reduced"},
		{"depth negative", map[string]any{"agents": map[string]any{"max_depth": int64(-1)}}, noTask, "access reduced"},
		{"depth text", map[string]any{"agents": map[string]any{"max_depth": "2"}}, noTask, "access reduced"},
		{"depth fraction", map[string]any{"agents": map[string]any{"max_depth": 1.5}}, noTask, "access reduced"},
		{"depth positive", map[string]any{"agents": map[string]any{"max_depth": int64(2)}}, "", "replaces `agents.max_depth`"},
		{"depth with agents off", map[string]any{"agents": map[string]any{"max_depth": int64(2), "enabled": false}}, noTask, "access reduced"},
		{"threads", map[string]any{"agents": map[string]any{"max_threads": int64(1)}}, "", ""},
		{"shell off as text", map[string]any{"features": map[string]any{"shell_tool": "false"}}, closed, "`features`"},
		{"shell off", map[string]any{"features": map[string]any{"shell_tool": false}}, closed, "`features`"},
		{"shell number", map[string]any{"features": map[string]any{"shell_tool": int64(0)}}, closed, "`features`"},
		{"feature web", map[string]any{"features": map[string]any{"web_search_request": false}}, noWeb, urlNotice},
		{"feature agents", map[string]any{"features": map[string]any{"multi_agent": false}}, noTask, "`features`"},
		{"feature apps", map[string]any{"features": map[string]any{"apps": false}}, noMCP, "`features`"},
		{"feature unrelated", map[string]any{"features": map[string]any{"memories": false}}, "", ""},
		{"feature on", map[string]any{"features": map[string]any{"shell_tool": true, "apps": true}}, "", ""},
		{"features malformed", map[string]any{"features": "off"}, closed, "`features`"},
	})
}

func TestOmpNestingLimits(t *testing.T) {
	number := func(text string) any { return json.Number(text) }
	pi := "tools: [read, grep, glob, bash, edit, write]\n"
	checkRestrictions(t, "pi", []restriction{
		{"pi false", map[string]any{"allowNestedSubagents": false}, pi, "access reduced"},
		{"pi false with tools", map[string]any{"tools": "read, subagent", "allowNestedSubagents": false}, "tools: [read]\n" + noMCP, "access reduced"},
		{"pi text", map[string]any{"tools": "read, subagent", "allowNestedSubagents": "true"}, "tools: [read]\n" + noMCP, "access reduced"},
		{"pi null", map[string]any{"tools": "read, subagent", "allowNestedSubagents": nil}, "tools: [read]\n" + noMCP, "access reduced"},
		{"pi depth zero", map[string]any{"maxSubagentDepth": number("0")}, pi, "access reduced"},
		{"pi depth zero with tools", map[string]any{"tools": "read, subagent", "maxSubagentDepth": number("0")}, "tools: [read]\n" + noMCP, "access reduced"},
		{"pi true", map[string]any{"tools": "read, subagent", "allowNestedSubagents": true}, "tools: [read, task]\n" + noMCP, ""},
	})
	checkRestrictions(t, "devin-local", []restriction{
		{"devin zero", map[string]any{"max-nesting": number("0")}, noTask, "access reduced"},
		{"devin negative", map[string]any{"max-nesting": number("-1")}, noTask, "access reduced"},
		{"devin text", map[string]any{"max-nesting": "none"}, noTask, "access reduced"},
		{"devin positive", map[string]any{"max-nesting": number("2")}, "", "task.maxRecursionDepth"},
		{"devin with tools", map[string]any{"max-nesting": number("2"), "allowed-tools": []any{"read"}}, closed, "`allowed-tools`"},
	})
}

func TestOmpCopilotAndGeminiRestrictions(t *testing.T) {
	servers := func(fields map[string]any) map[string]any { return map[string]any{"x": fields} }
	checkRestrictions(t, "copilot", []restriction{
		{"no agents", map[string]any{"agents": []any{}}, closed, "`agents`"},
		{"some agents", map[string]any{"agents": []any{"helper"}}, closed, "`agents`"},
		{"all agents", map[string]any{"agents": []any{"*"}}, "", ""},
		{"github limits", map[string]any{"github": map[string]any{"permissions": map[string]any{"issues": "read"}}}, noMCP, "`github`"},
		{"server tools", map[string]any{"mcp-servers": servers(map[string]any{"tools": []any{"get"}})}, noMCP, "`mcp-servers`"},
		{"server all tools", map[string]any{"mcp-servers": servers(map[string]any{"tools": []any{"*"}})}, "", ""},
		{"hooks", map[string]any{"hooks": map[string]any{"preToolUse": []any{map[string]any{"bash": "guard.sh"}}}}, closed, "`hooks`"},
		{"hooks with matcher", map[string]any{"hooks": map[string]any{"PreToolUse": []any{map[string]any{"matcher": "bash", "command": "guard.sh"}}}}, closed, "`hooks`"},
		{"hooks malformed", map[string]any{"hooks": "x"}, closed, "`hooks`"},
		{"hooks empty", map[string]any{"hooks": map[string]any{"preToolUse": []any{}}}, "", ""},
		{"hooks after use", map[string]any{"hooks": map[string]any{"postToolUse": []any{map[string]any{"bash": "log.sh"}}}}, "", ""},
	})
	// Older Gemini CLI files are read as Antigravity ones. Only "*" still means
	// every tool, so the other cases use it to show the server limits alone.
	checkRestrictions(t, "antigravity", []restriction{
		{"server exclusion", map[string]any{"tools": "*", "mcp_servers": servers(map[string]any{"exclude_tools": []any{"write"}})}, noMCP, "`mcp_servers`"},
		{"server inclusion", map[string]any{"tools": "*", "mcpServers": servers(map[string]any{"include_tools": []any{"get"}})}, noMCP, "`mcpServers`"},
		{"server definition", map[string]any{"tools": "*", "mcp_servers": servers(map[string]any{"command": "x"})}, noMCP, "`mcp_servers`"},
	})
}
