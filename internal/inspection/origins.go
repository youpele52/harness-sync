package inspection

import (
	"slices"

	"harness-sync/internal/agentname"
)

// SetOriginHints supplies import evidence before policy review. Only receipts
// matching both selected roots can exempt an item from reverse translation.
func (q *Request) SetOriginHints(target string, agents, skills agentname.Hints) {
	if !q.Offline(target) {
		return
	}
	if q.Routes == nil {
		q.Routes = make(map[string]Route)
	}
	q.Routes[target] = Route{agents: agents, skillOrigins: skills}
}

func (r Route) PreservedAgents() []string { return r.preserved }

func (q Request) preservedSkips(target string) int { return len(q.Routes[target].preserved) }

func (q Request) agentSkips(target string, names []string) []string {
	kept := q.Routes[target].preserved
	if len(kept) == 0 {
		return names
	}
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return slices.Contains(kept, name) })
}
