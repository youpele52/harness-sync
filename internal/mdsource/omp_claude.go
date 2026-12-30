package mdsource

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
)

var claudeOmpTools = map[string]string{
	"read": "read", "grep": "grep", "glob": "glob", "bash": "bash", "edit": "edit", "multiedit": "edit", "write": "write",
	"websearch": "web_search", "todowrite": "todo", "todoread": "todo", "askuserquestion": "ask", "task": "task", "agent": "task",
}

// These tools work through another omp tool, which the source must grant itself.
var claudeOmpNeeds = map[string]string{"ls": "read", "notebookread": "read", "webfetch": "read", "skill": "read", "notebookedit": "edit"}

// claudeGuarded maps every tool that a denial or hook can take away.
var claudeGuarded = func() map[string]string {
	tools := maps.Clone(claudeOmpTools)
	tools["notebookedit"], tools["powershell"], tools["monitor"], tools["webfetch"] = "edit", "bash", "bash", ""
	return tools
}()

var (
	plainToolName = regexp.MustCompile(`^[a-z0-9_-]+$`)
	wildcardTool  = regexp.MustCompile(`^[a-z0-9_*-]+$`)
)

func claudeOmpPolicy(metadata map[string]any, spawns ompSpawns) OmpPolicy {
	allowed, allowOK := toolNames(metadata["tools"])
	denied, denyOK := toolNames(metadata["disallowedTools"])
	if !allowOK {
		return closedOmpPolicy("tools")
	}
	if !denyOK {
		return closedOmpPolicy("disallowedTools")
	}
	l := newOmpLimiter()
	l.Translated = []string{"tools", "disallowedTools", "permissionMode"}
	all := metadata["tools"] == nil || len(allowed) == 1 && allowed[0] == "*"
	var agents, dropped, mcp, needs []string
	anyAgent := all
	if !all {
		l.Restricted, l.NoMCP = true, true
		clear(l.allowed)
		for _, entry := range allowed {
			head, scope, scoped := strings.Cut(entry, "(")
			key := strings.ToLower(strings.TrimSpace(head))
			tool := claudeOmpTools[key]
			switch {
			case tool == "task" && scoped:
				names, _ := toolNames(strings.TrimSuffix(strings.TrimSpace(scope), ")"))
				agents = append(agents, names...)
				l.allowed[tool] = true
			case isClaudeMCP(key):
				mcp = append(mcp, entry)
			case scoped || tool == "" && claudeOmpNeeds[key] == "":
				dropped = append(dropped, entry)
			case tool == "":
				needs = append(needs, entry)
			default:
				l.allowed[tool] = true
				anyAgent = anyAgent || tool == "task"
			}
		}
	}
	if len(denied) > 0 {
		l.Restricted = true
		fetches := slices.ContainsFunc(needs, func(name string) bool { return strings.EqualFold(name, "webfetch") })
		if !l.denyClaudeTools(denied, fetches) {
			return closedOmpPolicy("disallowedTools")
		}
	}
	if value := metadata["permissionMode"]; value != nil {
		switch value {
		case "plan", "dontAsk":
			l.limit(fmt.Sprintf("`permissionMode` `%s` allows no changes", value), true, ompWriteTools...)
		case "default", "manual", "acceptEdits", "auto", "bypassPermissions":
			l.Warn(OmpPromptsWarning)
		default:
			return closedOmpPolicy("permissionMode")
		}
	}
	l.guardClaudeHooks(metadata["hooks"])
	if l.allowed["task"] && !anyAgent {
		assigned, unknown := spawns(agents)
		if len(unknown) > 0 {
			l.Reduce("cannot start " + QuoteNames(unknown) + " in omp because no synced agent has that name")
		}
		l.Spawns = assigned
		if len(assigned) == 0 {
			delete(l.allowed, "task")
		}
	}
	for _, entry := range needs {
		if need := claudeOmpNeeds[strings.ToLower(entry)]; !l.allowed[need] {
			l.Reduce(fmt.Sprintf("`%s` needs `%s` in omp, which the source does not allow", entry, need))
		}
	}
	if len(dropped) > 0 {
		l.Reduce("omp cannot match " + QuoteNames(dropped) + ", so they were left out")
	}
	if len(mcp) > 0 {
		l.Reduce(QuoteNames(mcp) + " left out; the agent has no MCP servers in omp")
	}
	return l.finish()
}

const OmpPromptsWarning = "`permissionMode` only changes prompts here; omp uses its own approval settings"

// denyClaudeTools reports false for an entry it cannot interpret.
func (l *ompLimiter) denyClaudeTools(denied []string, fetches bool) bool {
	var inseparable, scopedDenials []string
	for _, entry := range denied {
		head, _, scoped := strings.Cut(entry, "(")
		key := strings.ToLower(strings.TrimSpace(head))
		literal, _, wildcard := strings.Cut(key, "*")
		mcp := isClaudeMCP(key) || wildcard && (strings.HasPrefix("mcp__", literal) || strings.HasPrefix(literal, "mcp"))
		l.NoMCP = l.NoMCP || mcp
		if key == "*" {
			clear(l.allowed)
			continue
		}
		if isClaudeMCP(key) {
			continue
		}
		if !wildcardTool.MatchString(key) {
			return false
		}
		found := false
		for name, tool := range claudeGuarded {
			if ok, _ := path.Match(key, name); !ok {
				continue
			}
			found = true
			delete(l.allowed, tool)
			l.webDenied = l.webDenied || name == "webfetch" || name == "websearch" && !fetches
		}
		if !found && !mcp {
			inseparable = append(inseparable, entry)
		} else if scoped {
			scopedDenials = append(scopedDenials, entry)
		}
	}
	if len(scopedDenials) > 0 {
		l.Reduce("omp cannot limit part of a tool, so " + QuoteNames(scopedDenials) + " removes the whole tool")
	}
	if len(inseparable) > 0 {
		l.Warn("omp cannot deny " + QuoteNames(inseparable) + " separately")
	}
	return true
}

func isClaudeMCP(key string) bool { return strings.HasPrefix(key, "mcp") && plainOrServer(key) }

// plainOrServer accepts a full MCP name, which may contain other characters.
func plainOrServer(key string) bool {
	return strings.HasPrefix(key, "mcp_") || plainToolName.MatchString(key)
}
