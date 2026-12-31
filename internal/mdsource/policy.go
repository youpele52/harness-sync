package mdsource

import (
	"fmt"
	"slices"
	"strings"
)

// Policy describes the source limits in neutral tool names. A target that
// cannot enforce them must warn when rendering. Use Allowed to read the tools: a
// policy can deny only MCP or web fetching and leave Tools empty.
type Policy struct {
	Tools       []string
	Restricted  bool // the source limits tools, so Tools is the full list
	Spawns      []string
	NoMCP       bool
	FetchDenied bool // the source limits fetching web pages
	Warnings    []string
	Translated  []string // source fields that need no "not translated" warning
}

// PolicyTarget describes how one harness differs from the shared rules.
type PolicyTarget struct {
	Name string // in warnings
	// ReadCovers means that `read` also opens URLs, lists folders and reads
	// notebooks and skills. FetchWarning says so when fetching is denied.
	ReadCovers   bool
	FetchWarning string
	GlobLists    bool   // glob also lists folders
	LimitWarning string // for every limited agent, if the limits may not hold
	LimitSummary string // the same for a list of agent names that follows
	LimitMCPOnly bool   // LimitWarning is only about MCP
	// AnyAgentOnly means that delegation cannot be limited to named agents.
	AnyAgentOnly       bool
	AdvisoryDelegation bool   // the target cannot disable delegation or enforce a list
	DelegationNeedsMCP bool   // helpers can use MCP even when the caller cannot
	NoSearchWarning    string // set if only shell commands can search
	// Lacks holds neutral tools without an equivalent. An agent that lists one
	// by name gets a warning.
	Lacks        []string
	DepthSetting string // the setting that replaces a nesting limit, if any
	Delegation   string // introduces the agents that a prompt may delegate to
	prepare      func(description string, p *Policy) string
	Frontmatter  func(name, description string, p Policy) string
}

// PolicyTargetFor returns nil for a target whose access rules are not mapped.
func PolicyTargetFor(target string) *PolicyTarget {
	switch target {
	case "omp":
		return &ompTarget
	case "grok":
		return &grokTarget
	case "antigravity":
		return &antigravityTarget
	case "muse":
		return &museTarget
	}
	return nil
}

func (t *PolicyTarget) depthWarning(field string) string {
	if t.DepthSetting == "" {
		return "the `" + field + "` limit is not carried over to " + t.Name
	}
	return t.Name + "'s `" + t.DepthSetting + "` setting replaces `" + field + "`"
}

// PromptsWarning covers a permission mode that does not limit access.
func (t *PolicyTarget) PromptsWarning() string {
	return "`permissionMode` only changes prompts here; " + t.Name + " uses its own approval settings"
}

var policyTools = []string{"read", "grep", "glob", "bash", "edit", "write", "web_search", "todo", "ask", "task"}

// Allowed lists the tools to write. Without a tool limit that is every tool,
// even when the policy denies MCP.
func (p Policy) Allowed() []string {
	if p.Restricted {
		return p.Tools
	}
	return slices.Clone(policyTools)
}

// Limited reports whether the source limits tools, fetching, delegation or MCP.
func (p Policy) Limited() bool {
	return p.Restricted || p.NoMCP || p.FetchDenied || len(p.Spawns) > 0
}

// DenyListing removes glob where it would list folders that the source keeps
// from the agent.
func (p *Policy) DenyListing(t *PolicyTarget) {
	if allowed := p.Allowed(); t.GlobLists && slices.Contains(allowed, "glob") {
		p.Tools, p.Restricted = slices.DeleteFunc(slices.Clone(allowed), func(tool string) bool { return tool == "glob" }), true
		p.Reduce("the source denies listing folders, which `glob` also does in " + t.Name + ", so the agent has no `glob` there")
	}
}

// Render writes the frontmatter and adds what the target cannot promise.
func (t *PolicyTarget) Render(name, description string, p *Policy) string {
	allowed := p.Allowed()
	if t.DelegationNeedsMCP && p.NoMCP && slices.Contains(allowed, "task") {
		p.Reduce("delegation disabled because " + t.Name + " helpers can use their own MCP servers")
		p.dropDelegation(allowed)
	}
	if t.NoSearchWarning != "" && !slices.Contains(allowed, "bash") && (slices.Contains(allowed, "grep") || slices.Contains(allowed, "glob")) {
		p.Reduce(t.NoSearchWarning)
	}
	if t.LimitWarning != "" && (p.NoMCP || p.Limited() && !t.LimitMCPOnly) {
		p.Warn(t.LimitWarning)
	}
	if t.prepare != nil {
		description = t.prepare(description, p)
	}
	return t.Frontmatter(name, description, *p)
}

// DropNamedAgents removes delegation where it would reach every agent.
func (p *Policy) DropNamedAgents(t *PolicyTarget) {
	if !t.AnyAgentOnly || len(p.Spawns) == 0 {
		return
	}
	p.Reduce(t.Name + " cannot limit which agents an agent starts, so it cannot start " + QuoteNames(p.Spawns) + " there")
	p.dropDelegation(p.Allowed())
}

func (p *Policy) dropDelegation(allowed []string) {
	if p.Restricted {
		allowed = slices.Clone(allowed)
	}
	p.Tools, p.Restricted = slices.DeleteFunc(allowed, func(tool string) bool { return tool == "task" }), true
	p.Spawns = nil
}

// SetFetch records a limit on fetching web pages. An unclear limit counts too,
// but only a certain one is worth a warning where `read` can fetch.
func (p *Policy) SetFetch(t *PolicyTarget, certain, unclear bool) {
	p.FetchDenied = certain || unclear
	if t.ReadCovers {
		if certain && slices.Contains(p.Allowed(), "read") {
			p.Warn(t.FetchWarning)
		}
	} else if p.FetchDenied {
		p.Reduce("the source limits web fetching, so the agent cannot fetch pages there")
		p.Tools, p.Restricted = p.Allowed(), true
	}
}

// SetTools restricts the agent to these tools, in a stable order.
func (p *Policy) SetTools(allowed map[string]bool) {
	p.Restricted, p.Tools = true, nil
	for _, tool := range policyTools {
		if allowed[tool] {
			p.Tools = append(p.Tools, tool)
		}
	}
}

func (p *Policy) Warn(text string) { p.Warnings = append(p.Warnings, text) }

// AccessReduced starts every warning about access that a target could not keep.
const AccessReduced = "access reduced: "

func (p *Policy) Reduce(text string) { p.Warn(AccessReduced + text) }

// limiter starts with every tool and takes away what cannot be enforced.
type limiter struct {
	Policy
	target                    *PolicyTarget
	allowed                   map[string]bool
	fetchDenied, fetchUnclear bool
	listDenied                bool
}

func newLimiter(t *PolicyTarget) *limiter {
	l := &limiter{target: t, allowed: map[string]bool{}}
	for _, tool := range policyTools {
		l.allowed[tool] = true
	}
	return l
}

// limit removes tools, and MCP when asked. It warns only about real losses.
func (l *limiter) limit(cause string, mcp bool, tools ...string) {
	var lost []string
	for _, tool := range policyTools {
		if l.allowed[tool] && slices.Contains(tools, tool) {
			if tool != "task" || !l.target.AdvisoryDelegation {
				lost = append(lost, "`"+tool+"`")
			}
			delete(l.allowed, tool)
			l.Restricted = true
		}
	}
	if mcp && !l.NoMCP {
		lost = append(lost, "MCP servers")
		l.NoMCP = true
	}
	if len(lost) > 0 {
		l.Reduce(cause + ", so the agent has no " + strings.Join(lost, ", ") + " there")
	}
}

// A tool listed in both tools and disallowedTools isn't lost in translation.
func (l *limiter) warnDropped(dropped, denied []string) {
	if len(dropped) > 0 && len(denied) > 0 {
		excluded := make(map[string]bool, len(denied))
		for _, name := range denied {
			excluded[strings.ToLower(name)] = true
		}
		dropped = slices.DeleteFunc(dropped, func(name string) bool { return excluded[strings.ToLower(name)] })
	}
	if len(dropped) > 0 {
		l.Reduce(l.target.Name + " cannot match " + QuoteNames(dropped) + ", so they were left out")
	}
}

func (l *limiter) finish() Policy {
	if !l.allowed["task"] {
		l.Spawns = nil
	}
	if l.Restricted {
		l.SetTools(l.allowed)
	}
	l.DropNamedAgents(l.target)
	if l.listDenied {
		l.DenyListing(l.target)
	}
	l.SetFetch(l.target, l.fetchDenied, l.fetchUnclear)
	return l.Policy
}

// permissionMode reports false for a value it cannot interpret.
func (l *limiter) permissionMode(value any) bool {
	switch value {
	case nil:
	case "plan", "dontAsk":
		l.limit(fmt.Sprintf("`permissionMode` `%s` allows no changes", value), true, writeTools...)
	case "default", "manual", "acceptEdits", "auto", "bypassPermissions":
		l.Warn(l.target.PromptsWarning())
	default:
		return false
	}
	return true
}

// guardAnyHook is for sources whose hook patterns use unknown tool names, so
// any hook before tool use may cover any tool.
func (l *limiter) guardAnyHook(hooks any) {
	events, ok := hooks.(map[string]any)
	guarded := !ok && hooks != nil
	for event := range events {
		guarded = guarded || strings.EqualFold(event, "PreToolUse") && len(hookMatchers(events, event)) > 0
	}
	if guarded {
		l.limit("`hooks` before tool use do not run in "+l.target.Name, true, policyTools...)
	}
}

// setSpawns records the matched helpers. A target with advisory delegation
// can still have native helpers under the unmatched names.
func (p *Policy) setSpawns(t *PolicyTarget, allowed map[string]bool, assigned, unknown []string) {
	if len(unknown) > 0 {
		if t.AdvisoryDelegation {
			p.Warn("no synced agent matches " + QuoteNames(unknown) + " in " + t.Name)
		} else {
			p.Reduce("cannot start " + QuoteNames(unknown) + " in " + t.Name + " because no synced agent has that name")
		}
	}
	p.Spawns = assigned
	if len(assigned) == 0 {
		delete(allowed, "task")
	}
}

func (l *limiter) limitSpawns(agents []string, spawns spawnNames) {
	assigned, unknown := spawns(agents)
	l.setSpawns(l.target, l.allowed, assigned, unknown)
}

// writeTools can change files, run commands or start another agent.
var writeTools = []string{"bash", "edit", "write", "task"}

// beyondReading is everything except reading and searching files.
var beyondReading = append([]string{"web_search", "todo", "ask"}, writeTools...)

// AgentWarnings names the agent, because sync reports merge equal warnings.
func (p Policy) AgentWarnings(name string) []string {
	var result []string
	for _, text := range p.Warnings {
		result = append(result, "agent `"+name+"`: "+text)
	}
	return result
}

// QuoteNames formats names for a warning.
func QuoteNames(names []string) string { return "`" + strings.Join(names, "`, `") + "`" }

// limitFields are the source fields, in any harness, that can limit an agent.
var limitFields = []string{
	"tools", "disallowedTools", "permissionMode", "hooks", // Claude Code, Grok
	"capabilityMode", "mcpInheritance", "readonly", "mcpServers", "inheritMcp", // Grok, old Cursor files, Antigravity
	"permission", "permissions", // OpenCode, Codex
	"excludeTools", "allowedAgents", "allowNestedSubagents", "maxSubagentDepth", "extensions", // Pi
	"sandbox_mode", "sandbox_workspace_write", "default_permissions", "approval_policy", "web_search", "features", "mcp_servers", "apps", "agents", // Codex
	"github", "mcp-servers", "allowed-tools", "max-nesting", "spawns", "mcp", // Copilot, Devin, omp
}

// TopLevel marks a warning about a field outside the agent itself.
const TopLevel = "at the top level of opencode.json"

// LimitField reports whether losing a source field can widen access.
func LimitField(name string) bool { return slices.Contains(limitFields, name) }
