package mdsource

import (
	"maps"
	"slices"
)

// Codex now ignores several of these keys in agent files. They still show what
// the author wanted the agent to be limited to.
func codexOmpPolicy(metadata map[string]any) OmpPolicy {
	l := newOmpLimiter()
	var unmapped []string
	closed := func(field string) { unmapped = append(unmapped, field) }
	limit := func(field string, mcp bool, tools ...string) {
		l.Translated = append(l.Translated, field)
		l.limit("`"+field+"` limits cannot be enforced in omp", mcp, tools...)
	}
	noWeb := func(field string) {
		l.webDenied = true
		limit(field, false, "web_search")
	}
	for _, item := range []struct{ field, readOnly, full string }{
		{"sandbox_mode", "read-only", "danger-full-access"}, {"default_permissions", ":read-only", ":danger-full-access"},
	} {
		switch value, exists := metadata[item.field]; {
		case !exists:
		case value == item.readOnly:
			limit(item.field, true, ompBeyondReading...)
		case value == item.full:
			l.Translated = append(l.Translated, item.field)
		default:
			closed(item.field)
		}
	}
	for _, field := range []string{"permissions", "sandbox_workspace_write"} {
		if _, exists := metadata[field]; exists {
			closed(field)
		}
	}
	switch value := metadata["approval_policy"].(type) {
	case nil:
	case string:
		switch value {
		case "never":
			l.Translated = append(l.Translated, "approval_policy")
		case "untrusted", "on-request", "on-failure":
			limit("approval_policy", true, ompWriteTools...)
		default:
			closed("approval_policy")
		}
	case map[string]any:
		if value["granular"] == nil {
			closed("approval_policy")
		} else {
			limit("approval_policy", true, ompWriteTools...)
		}
	default:
		closed("approval_policy")
	}
	// Cached and indexed search are narrower than omp's live search.
	if value, exists := metadata["web_search"]; exists && value != "live" && value != true {
		noWeb("web_search")
	}
	if value, exists := metadata["tools"]; exists {
		tools, ok := value.(map[string]any)
		if !ok {
			closed("tools")
		}
		for _, name := range slices.Sorted(maps.Keys(tools)) {
			if options, ok := tools[name].(map[string]any); ok && name == "web_search" && options["allowed_domains"] == nil || tools[name] == true {
				continue
			}
			if name == "web_search" {
				noWeb("tools")
			} else {
				closed("tools")
			}
		}
	}
	codexFeatures(metadata["features"], closed, limit, noWeb)
	if limitsServers(metadata["mcp_servers"], func(server map[string]any) bool {
		enabled, set := server["enabled"]
		mode, approval := server["default_tools_approval_mode"]
		return set && enabled != true || approval && mode != "auto" && mode != "approve" ||
			server["enabled_tools"] != nil || server["disabled_tools"] != nil || server["tools"] != nil
	}) {
		limit("mcp_servers", true)
	}
	if value := metadata["apps"]; value != nil && !allOn(value) {
		limit("apps", true)
	}
	if value := metadata["agents"]; value != nil {
		table, ok := value.(map[string]any)
		if enabled, set := table["enabled"]; !ok || set && enabled != true {
			limit("agents", false, "task")
		}
		if depth, set := table["max_depth"]; set && positiveNumber(depth) {
			l.Translated = append(l.Translated, "agents")
			l.Warn(ompDepthWarning("agents.max_depth"))
		} else if set {
			limit("agents.max_depth", false, "task")
			l.Translated = append(l.Translated, "agents")
		}
	}
	if len(unmapped) > 0 {
		return closedOmpPolicy(slices.Compact(unmapped)...)
	}
	return l.finish()
}

// Features that do not decide what an agent may access.
var codexNeutralFeatures = []string{
	"memories", "goals", "fast_mode", "ultrafast_mode", "shell_snapshot", "unified_exec", "personality", "prevent_idle_sleep",
	"enable_request_compression", "skill_mcp_dependency_install", "mcp_lazy_stdio_startup", "request_permissions_tool",
}

// codexFeatures fails closed for shell_tool, because Codex reads files through
// the shell, and for any feature without a clear omp equivalent.
func codexFeatures(value any, closed func(string), limit func(string, bool, ...string), noWeb func(string)) {
	if value == nil {
		return
	}
	features, ok := value.(map[string]any)
	if !ok {
		closed("features")
	}
	for _, name := range slices.Sorted(maps.Keys(features)) {
		if allOn(features[name]) || slices.Contains(codexNeutralFeatures, name) {
			continue
		}
		switch name {
		case "web_search", "web_search_cached", "web_search_request":
			noWeb("features")
		case "apps", "plugins", "remote_plugin":
			limit("features", true)
		case "multi_agent", "collab":
			limit("features", false, "task")
		default:
			closed("features")
		}
	}
}

// allOn accepts only true, or a table in which everything is true.
func allOn(value any) bool {
	table, ok := value.(map[string]any)
	if !ok {
		return value == true
	}
	for _, item := range table {
		if !allOn(item) {
			return false
		}
	}
	return true
}
