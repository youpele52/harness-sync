package opencode

import (
	"path"
	"slices"
	"strings"

	"harness-sync/internal/markdown"
	"harness-sync/internal/mdsource"
)

var permissionFields = []string{"tools", "permission", "permissions"}

// permissionLayer is one place that sets permissions, either the top level of
// the config or an agent. The raw text keeps the key order, which decides
// whether a later "*" overrides an earlier key.
type permissionLayer struct {
	fields map[string]any
	data   []byte
	path   []string
}

func (l permissionLayer) read() resolvedLayer {
	result := resolvedLayer{fields: make([]permissionField, len(permissionFields))}
	for i, name := range permissionFields {
		value, exists := l.fields[name]
		if !exists {
			continue
		}
		values, _ := value.(map[string]any)
		var order []string
		if values["*"] != nil {
			order = markdown.KeyOrder(l.data, append(slices.Clone(l.path), name)...)
		}
		rules := permissionRules(name, value, order)
		result.fields[i] = applyRules(name, rules)
	}
	return result
}

type access struct {
	allow bool
	plain bool // false for ask, patterns and unrecognised values
}

// permissionRule is one OpenCode entry. A narrow rule covers only some
// resources, so it can deny a tool but never grant it.
type permissionRule struct {
	action string
	access
	narrow bool
}

var toolActions = map[string][]string{
	"read": {"read"}, "grep": {"grep"}, "glob": {"glob"}, "find": {"glob"}, "bash": {"bash"}, "shell": {"bash"},
	"edit": {"edit", "write"}, "write": {"edit", "write"}, "patch": {"edit", "write"}, "apply_patch": {"edit", "write"}, "multiedit": {"edit", "write"},
	"task": {"task"}, "subagent": {"task"}, "websearch": {"web_search"}, "webfetch": {"webfetch"}, "list": {"ls"}, "ls": {"ls"},
	"todowrite": {"todowrite"}, "todoread": {"todoread"}, "question": {"question"},
	"external_directory": {"external_directory"},
}

// Known OpenCode actions without a neutral tool. Any other name may be an MCP tool.
var otherActions = []string{"skill", "question", "todowrite", "todoread", "lsp", "codesearch", "external_directory", "doom_loop", "generate_image", "execute", "batch", "invalid", "plan_enter", "plan_exit"}

// permissionField holds the outcome of one source field.
type permissionField struct {
	global   *access
	specific map[string]access
	mcp      map[string]access
	partial  []string // grants too narrow to express
}

func parseEffect(value any) access {
	return access{value == "allow", value == "allow" || value == "deny"}
}

// patternRule reads a V1 map such as {"*": "allow", "rm *": "deny"}.
func patternRule(action string, patterns map[string]any) permissionRule {
	rule := permissionRule{action: action, narrow: true}
	for _, value := range patterns {
		if !parseEffect(value).allow {
			return rule
		}
	}
	rule.narrow = patterns["*"] == nil
	rule.access = access{len(patterns) > 0, len(patterns) > 0}
	return rule
}

// exact matches denials in any case. A grant must be exact, so an inexact
// one counts as too narrow to express.
func (r *permissionRule) exact(raw string) {
	r.narrow = r.narrow || r.allow && raw != r.action
}

func mapRules(field string, values map[string]any, order []string) []permissionRule {
	var rules []permissionRule
	overridden := map[string]bool{}
	star := slices.Index(order, "*")
	for raw, value := range values {
		key := strings.ToLower(strings.TrimSpace(raw))
		rule := permissionRule{action: key, access: parseEffect(value)}
		if patterns, ok := value.(map[string]any); ok {
			rule = patternRule(key, patterns)
		}
		if field == "tools" {
			enabled, ok := value.(bool)
			rule = permissionRule{action: key, access: access{enabled, ok}}
		}
		rule.exact(raw)
		if i := slices.Index(order, raw); i < star || star < 0 {
			overridden[key] = true
		}
		rules = append(rules, rule)
	}
	// The last match wins in OpenCode. Without a known order, "*" overrides
	// grants. Denials always apply last.
	slices.SortFunc(rules, func(a, b permissionRule) int {
		rank := func(r permissionRule) string {
			switch {
			case r.action == "*":
				return "1"
			case r.allow && overridden[r.action]:
				return "0" + r.action
			case r.allow:
				return "2" + r.action
			}
			return "3" + r.action
		}
		return strings.Compare(rank(a), rank(b))
	})
	return rules
}

func listRules(values []any) []permissionRule {
	var rules []permissionRule
	for _, value := range values {
		item, _ := value.(map[string]any)
		raw, _ := item["action"].(string)
		action := strings.ToLower(strings.TrimSpace(raw))
		if action == "" {
			action = "*"
			item = nil
		}
		rule := permissionRule{action: action, access: parseEffect(item["effect"]), narrow: item["resource"] != "*"}
		rule.exact(raw)
		rule.plain = rule.plain && (rule.allow || !rule.narrow)
		rules = append(rules, rule)
	}
	return rules
}

func permissionRules(field string, value any, order []string) []permissionRule {
	switch value := value.(type) {
	case map[string]any:
		if field != "permissions" {
			return mapRules(field, value, order)
		}
	case []any:
		if field == "permissions" {
			return listRules(value)
		}
	case string:
		if field == "permission" {
			return []permissionRule{{action: "*", access: parseEffect(value)}}
		}
	}
	return []permissionRule{{action: "*"}}
}

func applyRules(field string, rules []permissionRule) permissionField {
	result := permissionField{specific: map[string]access{}, mcp: map[string]access{}}
	for _, rule := range rules {
		wildcard := strings.ContainsAny(rule.action, "*?[\\")
		if rule.allow && (rule.narrow || wildcard && rule.action != "*") {
			// A scoped allow isn't an allowlist. Unmatched resources keep
			// the earlier rule, including OpenCode's default allow.
			result.partial = append(result.partial, rule.action)
			continue
		}
		if rule.action == "*" {
			result.global = &rule.access
			clear(result.specific)
			clear(result.mcp)
			continue
		}
		tools := toolActions[rule.action]
		// Only OpenCode's own `edit` permission covers all file changes.
		if rule.allow && len(tools) == 2 && (field == "tools" || rule.action != "edit") {
			tools = []string{"edit"}
			if rule.action == "write" {
				tools = []string{"write"}
			}
		}
		if wildcard {
			for action, names := range toolActions {
				if ok, err := path.Match(rule.action, action); ok || err != nil {
					tools = append(slices.Clone(tools), names...)
				}
			}
		}
		for _, tool := range tools {
			result.specific[tool] = rule.access
		}
		if wildcard || tools == nil && !slices.Contains(otherActions, rule.action) {
			result.mcp[rule.action] = rule.access
		}
	}
	return result
}

// resolvedLayer holds the outcome of each field in one layer.
type resolvedLayer struct{ fields []permissionField }

// global reports whether the layer sets a value for everything.
func (l resolvedLayer) global() (set, denied bool) {
	for _, field := range l.fields {
		if field.global != nil {
			set, denied = true, denied || !field.global.allow
		}
	}
	return set, denied
}

// decide combines the fields. A specific denial always wins. OpenCode adds
// `permission` after `tools`, so its global denial also beats a `tools` grant.
func (l resolvedLayer) decide(tool string) (granted, denied, ignored bool) {
	for _, field := range l.fields {
		item, exists := field.specific[tool]
		denied = denied || exists && !item.allow
		granted = granted || exists && item.allow
	}
	if granted && !denied {
		for i, field := range l.fields {
			if _, exists := field.specific[tool]; exists || field.global == nil || field.global.allow {
				continue
			}
			// Only a valid tools: {"*": false} can yield to a sibling
			// grant. Null and malformed tool lists must stay closed.
			if !field.global.plain {
				return false, true, false
			}
			if permissionFields[i] != "tools" {
				return false, true, true
			}
		}
	}
	return granted && !denied, denied, false
}

type resolver struct {
	layers           []resolvedLayer // the agent first, then the config
	unclear, ignored []string
}

func (r *resolver) decide(tool string, byDefault bool) (allowed, denied bool) {
	for _, layer := range r.layers {
		granted, denied, ignored := layer.decide(tool)
		if ignored {
			r.ignored = append(r.ignored, tool)
		}
		if denied {
			for _, field := range layer.fields {
				if item, exists := field.specific[tool]; exists && !item.allow && !item.plain {
					r.unclear = append(r.unclear, tool)
				}
			}
			return false, true
		}
		if granted {
			return true, false
		}
		if set, denied := layer.global(); set {
			return byDefault && !denied, denied
		}
	}
	return byDefault, false
}

// active drops the config layer once the agent sets a value for everything.
func (r *resolver) active() []resolvedLayer {
	if set, _ := r.layers[0].global(); set {
		return r.layers[:1]
	}
	return r.layers
}

// outsideDenied reports a limit on folders outside the project. The agent's own
// value wins over the config's.
func (r *resolver) outsideDenied() bool {
	for _, layer := range r.active() {
		if granted, denied, ignored := layer.decide("external_directory"); granted || denied {
			return denied && !ignored
		}
	}
	return false
}

// agentPolicy applies an agent's own rules on top of base without widening them.
// delegates are the agents' names in the target.
func agentPolicy(t *mdsource.PolicyTarget, base, own permissionLayer, delegates []string) mdsource.Policy {
	p := mdsource.Policy{Translated: slices.Clone(permissionFields)}
	r := &resolver{layers: []resolvedLayer{own.read(), base.read()}}
	tools := map[string]bool{}
	for _, tool := range []string{"read", "grep", "glob", "bash", "edit", "write"} {
		tools[tool], _ = r.decide(tool, true)
	}
	delegate, _ := r.decide("task", true)
	tools["task"] = delegate && len(delegates) > 0
	search, searchDenied := r.decide("web_search", false)
	fetch, fetchDenied := r.decide("webfetch", false)
	list, listDenied := r.decide("ls", false)
	tools["web_search"] = search
	if !t.ReadCovers { // omp uses its own defaults for these
		extraTools(t, &p, r, tools)
	}
	for _, item := range []struct {
		tool   string
		wanted bool
	}{{"list", list}, {"webfetch", fetch}} {
		if item.wanted && !t.ReadCovers {
			p.Reduce(t.Name + " cannot match `" + item.tool + "`, so it was left out")
		} else if item.wanted && !tools["read"] {
			p.Reduce("`" + item.tool + "` needs `read` in " + t.Name + ", which the source does not allow")
		}
	}
	if tools["task"] {
		p.Spawns = delegates
		p.Translated = append(p.Translated, "delegates")
	} else if !t.AdvisoryDelegation {
		if len(delegates) > 0 {
			p.Reduce("the source denies delegation, so the agent cannot start " + mdsource.QuoteNames(delegates) + " in " + t.Name)
		} else if granted, _, _ := r.layers[0].decide("task"); granted {
			p.Reduce("this agent has no synced delegation targets in " + t.Name + ", so delegation is disabled")
		}
	}
	var lost []string
	fetchLimited := false
	for _, layer := range r.active() {
		if _, denied := layer.global(); denied {
			p.NoMCP = true
		}
		for _, field := range layer.fields {
			if field.global != nil && !field.global.plain {
				r.unclear = append(r.unclear, "*")
			}
			for _, action := range field.partial {
				if slices.Contains(otherActions, action) {
					continue
				}
				fetchLimited = fetchLimited || !fetch && slices.Contains(toolActions[action], "webfetch")
				listDenied = listDenied || !list && slices.Contains(toolActions[action], "ls")
				for _, tool := range toolActions[action] {
					if allowed, _ := r.decide(tool, tool != "web_search" && tool != "webfetch" && tool != "ls"); !allowed {
						r.unclear = append(r.unclear, action)
					}
				}
				if toolActions[action] == nil {
					lost = append(lost, action)
				}
			}
			for name, item := range field.mcp {
				if item.allow {
					lost = append(lost, name)
					continue
				}
				p.NoMCP = true
				if !item.plain {
					r.unclear = append(r.unclear, name)
				}
			}
		}
	}
	if r.outsideDenied() && (tools["bash"] || tools["edit"] || tools["write"]) {
		delete(tools, "bash")
		delete(tools, "edit")
		delete(tools, "write")
		p.Reduce(t.Name + " cannot enforce `external_directory`, so the agent has no `bash`, `edit` or `write` there")
	}
	if p.NoMCP && len(lost) > 0 {
		p.Reduce(t.Name + " cannot allow only " + quoteSet(lost) + ", so the agent has no MCP servers there")
	}
	r.warn(t, &p)
	p.SetTools(tools)
	p.DropNamedAgents(t)
	if listDenied {
		p.DenyListing(t)
	}
	p.SetFetch(t, !fetch && (fetchDenied || searchDenied), fetchLimited)
	return p
}

func quoteSet(names []string) string {
	names = slices.Clone(names)
	slices.Sort(names)
	return mdsource.QuoteNames(slices.Compact(names))
}
