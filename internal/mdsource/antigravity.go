package mdsource

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// AntigravityMCPWarning distinguishes the tested API route from account sign-in.
const AntigravityMCPWarning = "Antigravity blocked direct MCP calls in Linux API tests. MCP limits have not been verified with account sign-in."

const antigravityNoSearch = "Antigravity has no search tool for agents without command access."

var antigravityTarget = PolicyTarget{
	Name: "Antigravity", LimitWarning: AntigravityMCPWarning, LimitSummary: "Antigravity may not enforce the MCP limits of ", LimitMCPOnly: true,
	AnyAgentOnly: true, DelegationNeedsMCP: true, Lacks: []string{"todo", "ask"},
	NoSearchWarning: antigravityNoSearch, Frontmatter: antigravityFrontmatter,
}

// antigravityTools has every tool that hs may write. A misspelled name can
// hang the agent, and grep, glob, todo and ask have no working equivalent.
var antigravityTools = map[string][]string{
	"read": {"read_file"}, "bash": {"run_command", "manage_task"}, "edit": {"edit_file"}, "write": {"write_file"},
	"web_search": {"search_web"}, "task": {"invoke_subagent"},
}

// Without its default components, an agent has no other way to report back.
const antigravityReport = "send_message"

// antigravityFrontmatter always lists the tools, because Antigravity gives an
// agent without a list only a few of them. It always writes `inheritMcp` too,
// because the default is not documented.
func antigravityFrontmatter(name, description string, p Policy) string {
	quote := func(value string) string { data, _ := json.Marshal(value); return string(data) }
	allowed := p.Allowed()
	var tools []string
	for _, tool := range policyTools {
		if slices.Contains(allowed, tool) {
			tools = append(tools, antigravityTools[tool]...)
		}
	}
	extra := ""
	if p.Limited() {
		tools = append(tools, antigravityReport)
		extra = "excludeDefaultComponents: true\n"
	}
	return "---\nname: " + quote(name) + "\ndescription: " + quote(description) + "\ntools: [" + strings.Join(tools, ", ") + "]\n" +
		extra + "inheritMcp: " + strconv.FormatBool(!p.NoMCP) + "\n---\n"
}
