package mdsource

import (
	"fmt"
	"slices"
	"strings"
)

// grokNames maps Grok's own tool names back to neutral ones.
var grokNames = func() map[string]string {
	names := map[string]string{"Read": "read", "Grep": "grep"}
	for tool, all := range grokDeny {
		for _, name := range all {
			names[name] = tool
		}
	}
	return names
}()

// grokPolicy reads Grok agents and the older Cursor agents that `hs
// --import-from grok` accepts. A field it cannot interpret gives no access.
func grokPolicy(t *PolicyTarget, metadata map[string]any, spawns spawnNames) Policy {
	l := newLimiter(t)
	l.Translated = []string{"tools", "disallowedTools", "capabilityMode", "mcpInheritance", "readonly", "permissionMode", "hooks"}
	var unmapped []string
	closed := func(field string) { unmapped = append(unmapped, field) }
	// `tools` starts the list, so it comes first. Every other field only removes.
	if value, exists := metadata["tools"]; exists && !l.allowGrokTools(value, spawns) {
		closed("tools")
	}
	if value, exists := metadata["readonly"]; exists && value == true {
		l.limit("`readonly` allows only reading", true, beyondReading...)
	} else if exists && value != false {
		closed("readonly")
	}
	if value, exists := metadata["disallowedTools"]; exists && !l.denyGrokTools(value) {
		closed("disallowedTools")
	}
	if value, exists := metadata["capabilityMode"]; exists {
		cause := fmt.Sprintf("`capabilityMode` `%v` is limited", value)
		switch value {
		case "all":
		case "read-only":
			l.limit(cause, true, writeTools...)
		case "read-write":
			l.limit(cause, true, "bash", "task")
		case "execute":
			l.limit(cause, true, "edit", "write", "task")
		default:
			closed("capabilityMode")
		}
	}
	switch value, exists := metadata["mcpInheritance"]; {
	case !exists || value == "all":
	case value == "none":
		l.NoMCP = true
	default:
		servers, _ := value.(map[string]any)
		if len(servers) != 1 || servers["named"] == nil && servers["except"] == nil {
			closed("mcpInheritance")
		} else {
			l.limit("`mcpInheritance` limits cannot be enforced in "+t.Name, true)
		}
	}
	if _, exists := metadata["mcpServers"]; exists {
		closed("mcpServers")
	}
	if !l.permissionMode(metadata["permissionMode"]) {
		closed("permissionMode")
	}
	l.guardAnyHook(metadata["hooks"])
	if len(unmapped) > 0 {
		return closedPolicy(t, unmapped...)
	}
	return l.finish()
}

// allowGrokTools reports false when no entry names a Grok tool. Grok itself
// would then allow everything, which is unlikely to be what the author wants.
func (l *limiter) allowGrokTools(value any, spawns spawnNames) bool {
	entries, ok := toolNames(value)
	if !ok {
		return false
	}
	l.Restricted = true
	clear(l.allowed)
	var agents, dropped []string
	anyAgent, fetch, known := false, false, false
	for _, entry := range entries {
		head, scope, scoped := strings.Cut(entry, "(")
		head = strings.TrimSpace(head)
		tool := grokNames[head]
		switch {
		case tool == "task" && scoped:
			names, _ := toolNames(strings.TrimSuffix(strings.TrimSpace(scope), ")"))
			agents = append(agents, names...)
			l.allowed[tool] = true
		case slices.Contains(l.target.Lacks, tool) && !scoped:
			dropped = append(dropped, entry)
		case tool != "" && !scoped:
			l.allowed[tool] = true
			anyAgent = anyAgent || tool == "task"
		case head == "web_fetch" && !scoped && l.target.ReadCovers:
			fetch = true
		case !scoped && slices.Contains(slices.Concat(grokMCP, grokWaiting), head):
			// These serve MCP, which `tools` does not limit, or another tool.
		default:
			dropped = append(dropped, entry)
			known = known || slices.Contains(grokUnmapped, head)
			continue
		}
		known = true
	}
	if !known {
		return false
	}
	if l.allowed["task"] && !anyAgent {
		l.limitSpawns(agents, spawns)
	}
	if fetch && !l.allowed["read"] {
		l.Reduce("`web_fetch` needs `read` in " + l.target.Name + ", which the source does not allow")
	}
	if len(dropped) > 0 {
		l.Reduce(l.target.Name + " cannot match " + QuoteNames(dropped) + ", so they were left out")
	}
	return true
}

func (l *limiter) denyGrokTools(value any) bool {
	entries, ok := toolNames(value)
	if !ok {
		return false
	}
	var unknown, scopedDenials []string
	for _, entry := range entries {
		head, _, scoped := strings.Cut(entry, "(")
		head = strings.TrimSpace(head)
		same := func(name string) bool { return strings.EqualFold(name, head) }
		found := false
		for name, tool := range grokNames {
			if same(name) {
				found = true
				delete(l.allowed, tool)
				l.Restricted = true
			}
		}
		switch {
		case slices.ContainsFunc(grokMCP, same):
			l.NoMCP = true
		case same("web_fetch"):
			l.fetchDenied = true
		case slices.ContainsFunc(grokUnmapped, same), slices.ContainsFunc(grokWaiting, same):
		case !found:
			unknown = append(unknown, entry)
			continue
		}
		if scoped {
			scopedDenials = append(scopedDenials, entry)
		}
	}
	if len(scopedDenials) > 0 {
		l.Reduce(l.target.Name + " cannot limit part of a tool, so " + QuoteNames(scopedDenials) + " removes the whole tool")
	}
	if len(unknown) > 0 {
		l.NoMCP = true
		l.Reduce(QuoteNames(unknown) + " may be MCP tools, so the agent has no MCP servers in " + l.target.Name)
	}
	return true
}
