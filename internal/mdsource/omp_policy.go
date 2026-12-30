package mdsource

import (
	"encoding/json"
	"slices"
	"strings"
)

const OmpURLWarning = "omp's `read` can also open URLs; `fetch.enabled: false` turns that off for all agents."

var ompTarget = PolicyTarget{
	Name: "omp", ReadCovers: true, FetchWarning: OmpURLWarning, DepthSetting: "task.maxRecursionDepth",
	Delegation: "Use the `task` tool to delegate to these agents: ", Frontmatter: ompFrontmatter,
}

// ompFrontmatter follows omp's reading of its fields: an omitted `tools` means
// every tool, `tools` never limits MCP, and an empty `spawns` means any agent.
func ompFrontmatter(name, description string, p Policy) string {
	quote := func(value string) string { data, _ := json.Marshal(value); return string(data) }
	var out strings.Builder
	out.WriteString("---\nname: " + quote(name) + "\ndescription: " + quote(description) + "\n")
	if p.Restricted {
		out.WriteString("tools: [" + strings.Join(p.Tools, ", ") + "]\n")
	}
	if len(p.Spawns) > 0 && slices.Contains(p.Tools, "task") {
		names := make([]string, len(p.Spawns))
		for i, name := range p.Spawns {
			names[i] = quote(name)
		}
		out.WriteString("spawns: [" + strings.Join(names, ", ") + "]\n")
	}
	if p.NoMCP {
		out.WriteString("mcp: none\n")
	}
	out.WriteString("---\n")
	return out.String()
}
