package mdsource

import (
	"encoding/json"
	"strings"
)

// spawnNames maps allowed agent names to their names in the target.
type spawnNames func(names []string) (assigned, unknown []string)

func sourcePolicy(t *PolicyTarget, sourceID string, metadata map[string]any, spawns spawnNames) Policy {
	switch sourceID {
	case "claude-code":
		return claudePolicy(t, metadata, spawns)
	case "pi":
		return piPolicy(t, metadata, spawns)
	case "codex":
		return codexPolicy(t, metadata)
	case "grok":
		return grokPolicy(t, metadata, spawns)
	case "antigravity":
		return antigravityPolicy(t, metadata)
	case "muse":
		return musePolicy(t, metadata)
	case "droid":
		// offlineEligible admits only a default droid and only on targets
		// that can enforce both intrinsic exclusions with their tool list.
		l := newLimiter(t)
		l.limit("custom droids cannot delegate or ask the user", false, "task", "ask")
		if t == &antigravityTarget {
			l.Reduce("Antigravity has no direct search, web fetch or to-do equivalent")
		}
		return l.finish()
	}
	return fixedPolicy(t, sourceID, metadata, spawns)
}

// fixedPolicy covers sources whose tool lists have no safe mapping.
func fixedPolicy(t *PolicyTarget, sourceID string, metadata map[string]any, spawns spawnNames) Policy {
	l := newLimiter(t)
	// These fields are safe only when they allow everything.
	fields := map[string][]string{
		"copilot": {"tools", "agents"}, "devin-local": {"allowed-tools", "tools"},
	}[sourceID]
	if fields == nil {
		fields = []string{"tools"}
	}
	var unmapped []string
	for _, field := range fields {
		if value, exists := metadata[field]; exists {
			l.Translated = append(l.Translated, field)
			if sourceID != "copilot" || !allowsEverything(value) {
				unmapped = append(unmapped, field)
			}
		}
	}
	serverFields := []string{}
	switch sourceID {
	case "devin-local":
		if value, exists := metadata["max-nesting"]; exists {
			l.Translated = append(l.Translated, "max-nesting")
			if positiveNumber(value) {
				l.Warn(t.depthWarning("max-nesting"))
			} else {
				l.limit("`max-nesting` allows no further agents", false, "task")
			}
		}
	case "copilot":
		serverFields = []string{"mcp-servers", "mcpServers"}
		if metadata["github"] != nil {
			l.limit("`github` limits cannot be enforced in "+t.Name, true)
		}
		l.guardAnyHook(metadata["hooks"])
	case "omp":
		if value, exists := metadata["mcp"]; exists {
			l.Translated = append(l.Translated, "mcp")
			if value != nil {
				l.limit("`mcp` limits MCP servers", true)
			}
		}
		if value, exists := metadata["spawns"]; exists {
			l.Translated = append(l.Translated, "spawns")
			if !l.ompSpawns(value, spawns) {
				unmapped = append(unmapped, "spawns")
			}
		}
	}
	for _, field := range serverFields {
		limited := limitsServers(metadata[field], func(server map[string]any) bool {
			for _, key := range []string{"tools", "include_tools", "includeTools", "exclude_tools", "excludeTools"} {
				if value, exists := server[key]; exists && !(allowsEverything(value) && !strings.HasPrefix(key, "exclude")) {
					return true
				}
			}
			return false
		})
		if limited {
			l.limit("`"+field+"` limits cannot be enforced in "+t.Name, true)
		}
	}
	if len(unmapped) > 0 {
		return closedPolicy(t, unmapped...)
	}
	return l.finish()
}

// ompSpawns reports false for a value it cannot interpret. omp reads an empty
// list as no limit, but an author who wrote one more likely meant none.
func (l *limiter) ompSpawns(value any, spawns spawnNames) bool {
	if value == "*" {
		return true
	}
	names, ok := toolNames(value)
	if !ok {
		return false
	}
	// Without this, a list with no usable names would leave every tool.
	l.Restricted = true
	l.limitSpawns(names, spawns)
	if len(l.Spawns) == 0 && !l.target.AdvisoryDelegation {
		l.Reduce("`spawns` names no agent that can be started, so the agent has no `task` there")
	}
	return true
}

func allowsEverything(value any) bool {
	list, _ := value.([]any)
	return value == "*" || len(list) == 1 && list[0] == "*"
}

// limitsServers treats a malformed MCP server table as a limit.
func limitsServers(value any, limited func(map[string]any) bool) bool {
	if value == nil {
		return false
	}
	servers, ok := value.(map[string]any)
	for _, item := range servers {
		server, valid := item.(map[string]any)
		if !valid || limited(server) {
			return true
		}
	}
	return !ok
}

// positiveNumber accepts a whole number from YAML or JSON (json.Number) or TOML
// (int64).
func positiveNumber(value any) bool {
	if number, ok := value.(int64); ok {
		return number > 0
	}
	number, ok := value.(json.Number)
	return ok && number.String() != "0" && !strings.ContainsAny(number.String(), "-.eE")
}

func closedPolicy(t *PolicyTarget, fields ...string) Policy {
	p := Policy{Restricted: true, NoMCP: true, FetchDenied: true}
	p.Reduce(QuoteNames(fields) + " cannot be translated safely, so the agent has no tools or MCP servers in " + t.Name + " until you adjust it")
	return p
}

// toolNames reads a CSV string or a list. Commas inside parentheses do not split.
func toolNames(value any) ([]string, bool) {
	var parts []any
	switch value := value.(type) {
	case nil:
		return nil, true
	case string:
		parts = []any{value}
	case []any:
		parts = value
	default:
		return nil, false
	}
	var names []string
	for _, part := range parts {
		text, ok := part.(string)
		if !ok {
			return nil, false
		}
		depth, start := 0, 0
		for i, r := range text + "," {
			switch {
			case r == '(':
				depth++
			case r == ')':
				depth--
			case r == ',' && (depth == 0 || i == len(text)):
				if name := strings.TrimSpace(text[start:i]); name != "" {
					names = append(names, name)
				}
				start = i + 1
			}
			if depth < 0 {
				return nil, false
			}
		}
		if depth != 0 {
			return nil, false
		}
	}
	return names, true
}
