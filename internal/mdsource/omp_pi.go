package mdsource

import "slices"

var piTools = map[string]string{"read": "read", "grep": "grep", "find": "glob", "bash": "bash", "edit": "edit", "write": "write", "subagent": "task"}

func piPolicy(t *PolicyTarget, metadata map[string]any, spawns spawnNames) Policy {
	p := Policy{Translated: []string{"tools", "excludeTools", "allowedAgents", "maxSubagentDepth", "extensions", "allowNestedSubagents"}}
	// Pi reaches MCP through an extension.
	_, p.NoMCP = metadata["extensions"]
	rawTools, hasTools := metadata["tools"]
	rawAgents, hasAgents := metadata["allowedAgents"]
	depth, hasDepth := metadata["maxSubagentDepth"]
	nested, hasNested := metadata["allowNestedSubagents"]
	excluded, ok := toolNames(metadata["excludeTools"])
	if !ok {
		return closedPolicy(t, "excludeTools")
	}
	if !hasTools && !hasAgents && !hasDepth && len(excluded) == 0 && (!hasNested || nested == true) {
		return p
	}
	tools := map[string]bool{}
	var dropped []string
	if hasTools {
		names, ok := toolNames(rawTools)
		if !ok {
			return closedPolicy(t, "tools")
		}
		p.NoMCP = true
		for _, name := range names {
			if tool := piTools[name]; tool != "" {
				tools[tool] = true
			} else if name != "ls" || !t.ReadCovers {
				dropped = append(dropped, name)
			}
		}
		if slices.Contains(names, "ls") && t.ReadCovers && !tools["read"] {
			p.Reduce("`ls` needs `read` in " + t.Name + ", which the source does not allow")
		}
	} else {
		for _, tool := range piTools {
			tools[tool] = tool != "task" || hasNested
		}
	}
	if hasNested && nested != true && tools["task"] {
		delete(tools, "task")
		p.Reduce("`allowNestedSubagents` is off, so the agent has no `task` there")
	}
	webDenied, listDenied := false, false
	var maybeMCP []string
	for _, name := range excluded {
		switch {
		case name == "*":
			clear(tools)
			webDenied = true
			p.NoMCP = true
		case piTools[name] != "":
			delete(tools, piTools[name])
		case name == "web_search" || name == "fetch_content" || name == "web_fetch" || name == "webfetch":
			webDenied = true
		case name == "ls":
			listDenied = true
		default:
			maybeMCP = append(maybeMCP, name)
			p.NoMCP = true
		}
	}
	if hasDepth {
		if !positiveNumber(depth) {
			// Without other fields, the agent could have started others.
			if tools["task"] || !hasTools && !hasNested {
				p.Reduce("`maxSubagentDepth` allows no further agents, so the agent has no `task` there")
			}
			delete(tools, "task")
		} else if tools["task"] {
			p.Warn(t.depthWarning("maxSubagentDepth"))
		}
	}
	if hasAgents && tools["task"] {
		names, ok := toolNames(rawAgents)
		assigned, unknown := spawns(names)
		if !ok {
			assigned, unknown = nil, []string{"allowedAgents"}
		}
		if len(unknown) > 0 {
			p.Reduce("cannot start " + QuoteNames(unknown) + " in " + t.Name + " because no synced agent has that name")
		}
		p.Spawns = assigned
		if len(assigned) == 0 {
			delete(tools, "task")
		}
	}
	if len(dropped) > 0 {
		p.Reduce(t.Name + " cannot match " + QuoteNames(dropped) + ", so they were left out")
	}
	if len(maybeMCP) > 0 {
		p.Reduce(QuoteNames(maybeMCP) + " may be MCP tools, so the agent has no MCP servers in " + t.Name)
	}
	p.SetTools(tools)
	p.DropNamedAgents(t)
	if listDenied {
		p.DenyListing(t)
	}
	p.SetFetch(t, webDenied, false)
	return p
}
