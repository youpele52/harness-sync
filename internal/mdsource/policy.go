package mdsource

import (
	"slices"
	"strings"
)

// Policy is what an agent may do in a target, in neutral tool names. It may be
// narrower than the source, never wider. Use Allowed to read the tools: a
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
	DepthSetting string // the setting that replaces a nesting limit, if any
	Delegation   string // introduces the agents that a prompt may delegate to
	Frontmatter  func(name, description string, p Policy) string
}

// PolicyTargetFor returns nil for a target whose access rules are not mapped.
func PolicyTargetFor(target string) *PolicyTarget {
	if target == "omp" {
		return &ompTarget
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
			lost = append(lost, "`"+tool+"`")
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

func (l *limiter) finish() Policy {
	if l.Restricted {
		l.SetTools(l.allowed)
	}
	l.SetFetch(l.target, l.fetchDenied, l.fetchUnclear)
	return l.Policy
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
