package mdsource

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"harness-sync/internal/markdown"
)

// ParseGrokAgent keeps Grok's literal ID when a bare name such as "on" or
// "123" would otherwise be rejected or typed as a non-string by YAML.
func ParseGrokAgent(data []byte) (markdown.Document, error) {
	doc, err := markdown.Parse(data)
	if _, ok := doc.Metadata["name"].(string); ok {
		return doc, err
	}
	rest, ok := bytes.CutPrefix(data, []byte("---\nname: "))
	if !ok {
		rest, ok = bytes.CutPrefix(data, []byte("---\r\nname: "))
	}
	name, tail, found := bytes.Cut(rest, []byte("\n"))
	name = bytes.TrimSuffix(name, []byte("\r"))
	if !ok || !found || !ValidName(string(name)) {
		return doc, err
	}
	return markdown.Parse(append([]byte("---\nname: \""+string(name)+"\"\n"), tail...))
}

// GrokLimitWarning covers a run mode whose handling of limits is not known.
const GrokLimitWarning = "Grok may not enforce this agent's tool limits in one of its run modes."

const GrokMCPWarning = "Grok Build can still call MCP servers, so hs skips agents that restrict MCP."

var grokTarget = PolicyTarget{
	Name: "Grok Build", GlobLists: true, Lacks: []string{"ask"}, LimitWarning: GrokLimitWarning,
	LimitSummary: "one of Grok Build's run modes may not enforce the tool limits of ",
	Delegation:   "Use the `Agent` tool to delegate to these agents: ", Frontmatter: grokFrontmatter,
}

// grokAllow is the only source of names in `tools`. A single name that Grok
// does not know removes every limit, so add one only after checking it.
// Subagents never get a tool for questions, so `ask` has no entry.
var grokAllow = map[string]string{
	"read": "read_file", "grep": "grep", "glob": "list_dir", "bash": "run_terminal_cmd", "edit": "search_replace",
	"write": "write", "web_search": "web_search", "todo": "todo_write", "task": "Agent",
}

// An empty list also removes every limit, so it holds this harmless tool.
const grokPlaceholder = "todo_write"

// grokDeny has every known name of a tool, because the run modes differ.
// Unknown names are harmless here.
var grokDeny = map[string][]string{
	"read":       {"read_file", "hashline_read", "read_tool_call"},
	"grep":       {"grep", "hashline_grep"},
	"glob":       {"list_dir"},
	"bash":       {"run_terminal_cmd", "run_terminal_command", "Shell", "shell_tool_call"},
	"edit":       {"search_replace", "hashline_edit", "StrReplace", "EditNotebook", "edit_tool_call"},
	"write":      {"write"},
	"web_search": {"web_search"},
	"todo":       {"todo_write"},
	"task":       {"Agent", "task", "spawn_subagent"},
}

var (
	grokWaiting = []string{"Await", "get_task_output", "wait_tasks", "kill_task"}
	grokMCP     = []string{"CallMcpTool", "GetMcpTools", "FetchMcpResource", "ListMcpResources", "search_tool", "use_tool"}
	// grokUnmapped tools have no neutral name, so no limited agent gets them.
	grokUnmapped = []string{
		"web_fetch", "XSearch", "Delete", "Execute", "workflow", "monitor", "scheduler_create", "scheduler_delete", "scheduler_list",
		"lsp", "ReadLints", "image_gen", "image_edit", "GenerateImage", "GenerateVideo", "CreateGoal", "UpdateGoal", "CreatePlan",
		"SwitchMode", "enter_plan_mode", "AskQuestion", "SendFeedback",
	}
)

// grokFrontmatter writes no limits for an unlimited agent. Otherwise it lists
// both the allowed and the denied tools, because Grok can add tools by itself.
func grokFrontmatter(name, description string, p Policy) string {
	quote := func(value string) string { data, _ := json.Marshal(value); return string(data) }
	var out strings.Builder
	// The daemon treats quotes around a name as part of the tool's agent ID.
	// Both source readers require lowercase alphanumeric, hyphenated names.
	out.WriteString("---\nname: " + name + "\ndescription: " + quote(description) + "\n")
	if p.Limited() {
		allow, deny := grokTools(p)
		for i, tool := range allow {
			if strings.Contains(tool, "(") {
				allow[i] = quote(tool)
			}
		}
		out.WriteString("tools: [" + strings.Join(allow, ", ") + "]\ndisallowedTools: [" + strings.Join(deny, ", ") + "]\n")
	}
	out.WriteString("---\n")
	return out.String()
}

func grokTools(p Policy) (allow, deny []string) {
	allowed := p.Allowed()
	for _, tool := range policyTools {
		name := grokAllow[tool]
		switch {
		case name == "":
		case !slices.Contains(allowed, tool):
			deny = append(deny, grokDeny[tool]...)
		case tool == "task" && len(p.Spawns) > 0:
			allow = append(allow, name+"("+strings.Join(p.Spawns, ", ")+")")
		default:
			allow = append(allow, name)
		}
	}
	if len(allow) == 0 {
		allow = []string{grokPlaceholder}
		deny = slices.DeleteFunc(deny, func(name string) bool { return name == grokPlaceholder })
	}
	if !slices.Contains(allowed, "bash") && !slices.Contains(allowed, "task") {
		deny = append(deny, grokWaiting...)
	}
	return allow, append(deny, grokUnmapped...)
}
