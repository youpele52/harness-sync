package mdsource

import "slices"

var piOmpTools = map[string]string{"read": "read", "grep": "grep", "find": "glob", "bash": "bash", "edit": "edit", "write": "write", "subagent": "task"}

func piOmpPolicy(metadata map[string]any, spawns ompSpawns) OmpPolicy {
	p := OmpPolicy{Translated: []string{"tools", "excludeTools", "allowedAgents", "maxSubagentDepth", "extensions", "allowNestedSubagents"}}
	// Pi reaches MCP through an extension.
	_, p.NoMCP = metadata["extensions"]
	rawTools, hasTools := metadata["tools"]
	rawAgents, hasAgents := metadata["allowedAgents"]
	depth, hasDepth := metadata["maxSubagentDepth"]
	nested, hasNested := metadata["allowNestedSubagents"]
	excluded, ok := toolNames(metadata["excludeTools"])
	if !ok {
		return closedOmpPolicy("excludeTools")
	}
	if !hasTools && !hasAgents && !hasDepth && len(excluded) == 0 && (!hasNested || nested == true) {
		return p
	}
	tools := map[string]bool{}
	var dropped []string
	if hasTools {
		names, ok := toolNames(rawTools)
		if !ok {
			return closedOmpPolicy("tools")
		}
		p.NoMCP = true
		for _, name := range names {
			if tool := piOmpTools[name]; tool != "" {
				tools[tool] = true
			} else if name != "ls" {
				dropped = append(dropped, name)
			}
		}
		if slices.Contains(names, "ls") && !tools["read"] {
			p.Reduce("`ls` needs `read` in omp, which the source does not allow")
		}
	} else {
		for _, tool := range piOmpTools {
			tools[tool] = tool != "task" || hasNested
		}
	}
	if hasNested && nested != true && tools["task"] {
		delete(tools, "task")
		p.Reduce("`allowNestedSubagents` is off, so the agent has no `task` there")
	}
	webDenied := false
	var maybeMCP []string
	for _, name := range excluded {
		switch {
		case name == "*":
			clear(tools)
			p.NoMCP = true
		case piOmpTools[name] != "":
			delete(tools, piOmpTools[name])
		case name == "web_search" || name == "fetch_content" || name == "web_fetch" || name == "webfetch":
			webDenied = true
		case name != "ls":
			maybeMCP = append(maybeMCP, name)
			p.NoMCP = true
		}
	}
	if hasDepth {
		if !positiveNumber(depth) {
			// Without other fields, an omp agent could have started others.
			if tools["task"] || !hasTools && !hasNested {
				p.Reduce("`maxSubagentDepth` allows no further agents, so the agent has no `task` there")
			}
			delete(tools, "task")
		} else if tools["task"] {
			p.Warn(ompDepthWarning("maxSubagentDepth"))
		}
	}
	if hasAgents && tools["task"] {
		names, ok := toolNames(rawAgents)
		assigned, unknown := spawns(names)
		if !ok {
			assigned, unknown = nil, []string{"allowedAgents"}
		}
		if len(unknown) > 0 {
			p.Reduce("cannot start " + QuoteNames(unknown) + " in omp because no synced agent has that name")
		}
		p.Spawns = assigned
		if len(assigned) == 0 {
			delete(tools, "task")
		}
	}
	if len(dropped) > 0 {
		p.Reduce("omp cannot match " + QuoteNames(dropped) + ", so they were left out")
	}
	if len(maybeMCP) > 0 {
		p.Reduce(QuoteNames(maybeMCP) + " may be MCP tools, so the agent has no MCP servers in omp")
	}
	if tools["read"] && webDenied {
		p.Warn(OmpURLWarning)
	}
	p.SetTools(tools)
	return p
}
