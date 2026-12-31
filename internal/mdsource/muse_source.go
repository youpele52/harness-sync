package mdsource

import (
	"slices"
	"strings"
)

func musePolicy(t *PolicyTarget, metadata map[string]any) Policy {
	l := newLimiter(t)
	l.Translated = []string{"tools", "disallowedTools"}
	var unmapped []string
	for field := range metadata {
		switch field {
		case "name", "description", "model", "effort", "tools", "disallowedTools":
		default:
			unmapped = append(unmapped, field)
		}
	}
	if len(unmapped) > 0 {
		slices.Sort(unmapped)
		return closedPolicy(t, unmapped...)
	}
	_, listed := metadata["tools"]
	if listed {
		// Helpers in Muse inherit these limits. Granting task on another
		// target could let an unrestricted helper bypass the list.
		clear(l.allowed)
		l.Restricted, l.NoMCP, l.fetchDenied = true, true, true
		// Filename search does not grant a general folder listing tool.
		l.listDenied = true
		if !t.AdvisoryDelegation {
			l.Reduce("Muse Code helpers inherit the tool list, so delegation is disabled in " + t.Name + " where helpers could bypass it")
		}
	}
	for _, field := range l.Translated {
		value, exists := metadata[field]
		if !exists {
			continue
		}
		entries, ok := value.([]any)
		if !ok {
			return closedPolicy(t, field)
		}
		grant := field == "tools"
		for _, item := range entries {
			name, ok := item.(string)
			if !ok || name == "" {
				return closedPolicy(t, field)
			}
			switch name {
			case "search":
				l.allowed["grep"], l.allowed["glob"] = grant, grant
				l.Restricted = true
			case "web_fetch":
				l.fetchDenied = !grant
			case "bash_input", "powershell_input":
				// Input alone does not grant permission to run commands.
				if !grant {
					l.limit("`"+name+"` is denied", false, "bash")
				} else if !slices.Contains(entries, any(strings.TrimSuffix(name, "_input"))) {
					l.Reduce("`" + name + "` alone does not grant command access in " + t.Name)
				}
			default:
				if strings.HasPrefix(name, "mcp__") {
					l.NoMCP = true
					l.Reduce("cannot match `" + name + "`, so the agent has no MCP servers in " + t.Name)
				} else if tool := museNames[name]; tool != "" {
					l.allowed[tool] = grant
					l.Restricted = true
				} else if grant {
					l.Reduce(t.Name + " cannot match `" + name + "`, so it was left out")
				} else {
					return closedPolicy(t, field)
				}
			}
		}
	}
	if listed && !l.fetchDenied && !(t.ReadCovers && l.allowed["read"]) {
		l.Reduce(t.Name + " cannot match `web_fetch` with these tools, so it was left out")
	}
	if !listed && (l.Restricted || l.NoMCP || l.fetchDenied) {
		l.limit("helpers may not inherit Muse Code's limits in "+t.Name, false, "task")
	}
	return l.finish()
}

// Accept agents authored on either platform.
var museNames = map[string]string{
	"read_file": "read", "edit_file": "edit", "write_file": "write",
	"web_search": "web_search", "bash": "bash", "powershell": "bash",
}
