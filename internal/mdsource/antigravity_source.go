package mdsource

import (
	"maps"
	"slices"
)

// antigravityNames maps Antigravity's tools back to neutral ones. An empty
// value is a tool that every agent may have.
var antigravityNames = func() map[string]string {
	names := map[string]string{"manage_task": "", antigravityReport: ""}
	for tool, all := range antigravityTools {
		for _, name := range all {
			if _, exists := names[name]; !exists {
				names[name] = tool
			}
		}
	}
	return names
}()

// antigravityPolicy reads Antigravity agents and the older Gemini CLI agents
// that `hs --import-from antigravity` accepts. Nothing in a file tells the two
// apart for certain, so a missing field always has its narrower meaning.
func antigravityPolicy(t *PolicyTarget, metadata map[string]any) Policy {
	l := newLimiter(t)
	l.Translated = []string{"tools", "inheritMcp", "excludeDefaultComponents", "mcpServers", "mcp_servers"}
	var unmapped []string
	closed := func(field string) { unmapped = append(unmapped, field) }
	value, listed := metadata["tools"]
	all := listed && allowsEverything(value) // only Gemini CLI knows "*"
	// `tools` starts the list, so it comes first. Every other field only removes.
	switch {
	case all:
	case !listed:
		l.limit("an Antigravity agent without `tools` can only read", false, beyondReading...)
	case !l.allowAntigravityTools(value):
		closed("tools")
	}
	switch value, exists := metadata["inheritMcp"]; {
	case value == true:
	case value == false:
		l.NoMCP = true
	case exists:
		closed("inheritMcp")
	case !all:
		l.limit("`inheritMcp` is not set and its default is not documented", true)
	}
	for _, field := range []string{"mcpServers", "mcp_servers"} {
		if _, exists := metadata[field]; exists {
			l.limit("`"+field+"` cannot be matched in "+t.Name, true)
		}
	}
	if value, exists := metadata["excludeDefaultComponents"]; exists && value != true && value != false {
		closed("excludeDefaultComponents")
	}
	// `agents` only lists files that the agent needs. Any other field that
	// looks like a limit may be one that Antigravity itself ignores.
	for _, field := range slices.Sorted(maps.Keys(metadata)) {
		if LimitField(field) && field != "agents" && !slices.Contains(l.Translated, field) {
			closed(field)
		}
	}
	if len(unmapped) > 0 {
		return closedPolicy(t, unmapped...)
	}
	return l.finish()
}

// allowAntigravityTools reports false when no entry names a known tool.
func (l *limiter) allowAntigravityTools(value any) bool {
	entries, ok := toolNames(value)
	if !ok {
		return false
	}
	l.Restricted = true
	clear(l.allowed)
	var dropped []string
	for _, entry := range entries {
		if tool, known := antigravityNames[entry]; !known {
			dropped = append(dropped, entry)
		} else if tool != "" {
			l.allowed[tool] = true
		}
	}
	if len(dropped) == len(entries) {
		return false
	}
	if len(dropped) > 0 {
		l.Reduce(l.target.Name + " cannot match " + QuoteNames(dropped) + ", so they were left out")
	}
	return true
}
