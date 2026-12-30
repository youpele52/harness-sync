package mdsource

import (
	"encoding/json"
	"slices"
	"strings"
)

// OmpPolicy is an agent's access in omp. It may be narrower than the source,
// never wider. An omitted omp `tools` field means every tool, `tools` never
// limits MCP, and an empty `spawns` list is read as "any agent".
type OmpPolicy struct {
	Tools      []string
	Restricted bool // write tools, even when the list is empty
	Spawns     []string
	NoMCP      bool
	Warnings   []string
	Translated []string // source fields that need no "not translated" warning
}

const OmpURLWarning = "omp's `read` can also open URLs; `fetch.enabled: false` turns that off for all agents."

var ompTools = []string{"read", "grep", "glob", "bash", "edit", "write", "web_search", "todo", "ask", "task"}

// SetTools restricts the agent to these tools, in a stable order.
func (p *OmpPolicy) SetTools(allowed map[string]bool) {
	p.Restricted, p.Tools = true, nil
	for _, tool := range ompTools {
		if allowed[tool] {
			p.Tools = append(p.Tools, tool)
		}
	}
}

func (p *OmpPolicy) Warn(text string) { p.Warnings = append(p.Warnings, text) }

// OmpReduced starts every warning about access that omp could not keep.
const OmpReduced = "access reduced: "

func (p *OmpPolicy) Reduce(text string) { p.Warn(OmpReduced + text) }

// ompLimiter starts with every omp tool and takes away what cannot be enforced.
type ompLimiter struct {
	OmpPolicy
	allowed   map[string]bool
	webDenied bool
}

func newOmpLimiter() *ompLimiter {
	l := &ompLimiter{allowed: map[string]bool{}}
	for _, tool := range ompTools {
		l.allowed[tool] = true
	}
	return l
}

// limit removes tools, and MCP when asked. It warns only about real losses.
func (l *ompLimiter) limit(cause string, mcp bool, tools ...string) {
	var lost []string
	for _, tool := range ompTools {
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

func (l *ompLimiter) finish() OmpPolicy {
	if l.allowed["read"] && l.webDenied {
		l.Warn(OmpURLWarning)
	}
	if l.Restricted {
		l.SetTools(l.allowed)
	}
	return l.OmpPolicy
}

// ompWriteTools can change files, run commands or start another agent.
var ompWriteTools = []string{"bash", "edit", "write", "task"}

// ompBeyondReading is everything except reading and searching files.
var ompBeyondReading = append([]string{"web_search", "todo", "ask"}, ompWriteTools...)

// AgentWarnings names the agent, because sync reports merge equal warnings.
func (p OmpPolicy) AgentWarnings(name string) []string {
	var result []string
	for _, text := range p.Warnings {
		result = append(result, "agent `"+name+"`: "+text)
	}
	return result
}

func OmpFrontmatter(name, description string, p OmpPolicy) string {
	quote := func(value string) string { data, _ := json.Marshal(value); return string(data) }
	var out strings.Builder
	out.WriteString("---\nname: " + quote(name) + "\ndescription: " + quote(description) + "\n")
	if p.Restricted {
		out.WriteString("tools: [" + strings.Join(p.Tools, ", ") + "]\n")
	}
	if len(p.Spawns) > 0 && slices.Contains(p.Tools, "task") {
		names := make([]string, len(p.Spawns))
		for i, name := range p.Spawns {
			names[i] = quote(name)
		}
		out.WriteString("spawns: [" + strings.Join(names, ", ") + "]\n")
	}
	if p.NoMCP {
		out.WriteString("mcp: none\n")
	}
	out.WriteString("---\n")
	return out.String()
}

// QuoteNames formats names for a warning.
func QuoteNames(names []string) string { return "`" + strings.Join(names, "`, `") + "`" }
