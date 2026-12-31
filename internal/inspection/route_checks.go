package inspection

import (
	"fmt"
	"strings"
)

func (q Request) agentCounts(target string) (int, []string) {
	if target == "" {
		return len(q.Agents), nil
	}
	for _, render := range q.Rendered {
		if render.Target == Renderer(target) {
			return len(render.Agents), q.agentSkips(target, render.Skipped)
		}
	}
	return 0, q.agentSkips(target, q.Agents)
}

// Counts keeps source totals for mixed batches, where eligibility varies.
func (q Request) Counts() (int, int) {
	if len(q.Targets) == 1 && q.Offline(q.Targets[0].Name) {
		target := q.Targets[0].Name
		count, _ := q.agentCounts(target)
		return len(q.Eligible(target)), count
	}
	if route, ok := q.Routes[""]; ok {
		return len(route.skills), len(q.Agents)
	}
	return len(q.Portability.Shared), len(q.Agents)
}

func (q Request) Withheld(target string, agents bool) bool {
	if !q.Offline(target) {
		return false
	}
	if q.Incomplete() {
		return true
	}
	if agents {
		_, skipped := q.agentCounts(target)
		return len(skipped) != 0
	}
	r := q.Routes[target]
	return r.unverified || len(r.skipped)+len(q.Portability.Excluded) != 0
}

func (q Request) RouteWarnings(target string) []string {
	if !q.Offline(target) {
		return nil
	}
	var warnings []string
	if target == "kiro" || q.Source == "kiro" {
		warnings = append(warnings, "Kiro CLI V3 only: offline definitions; native recognition, permissions and inherited resources are not verified")
	}
	if target == "droid" || q.Source == "droid" {
		warnings = append(warnings, "Factory Droid: offline definitions; runtime permissions and project overrides are not verified")
	}
	warnings = append(warnings, q.Routes[target].warnings...)
	_, skipped := q.agentCounts(target)
	for _, name := range skipped {
		reason := "source restrictions or required fields cannot be verified offline"
		switch {
		case target == "pi" && !q.PreparePi:
			reason = "Pi agent preparation is not enabled"
		case q.Source == "droid" && target != "omp" && target != "antigravity":
			reason = "cannot verify that both delegation and AskUser remain disabled"
		case q.Source == "antigravity":
			reason = "cannot verify Antigravity tool and MCP limits"
		}
		warnings = append(warnings, fmt.Sprintf("%s: agent %s withheld: %s; any previous copy remains available", target, name, reason))
	}
	return warnings
}

// CheckRoutes rejects an incomplete request before it can appear to be a
// successful empty plan, including when a second destination has work.
func (q Request) CheckRoutes() error {
	if route, ok := q.Routes[""]; ok && len(route.skills)+len(q.Agents) == 0 && len(route.skipped)+len(q.Issues)+len(q.Portability.Excluded) != 0 {
		return fmt.Errorf("%s has no usable definitions; run hs validate --source %s", q.Source, q.Source)
	}
	for _, t := range q.Targets {
		if !q.Offline(t.Name) {
			continue
		}
		r, ok := q.Routes[t.Name]
		if !ok || len(r.skills)+len(r.skipped)+r.keptSkills != len(q.Portability.Shared) {
			return fmt.Errorf("%s: missing offline skill review", t.Name)
		}
		accepted, skipped := q.agentCounts(t.Name)
		if accepted+len(skipped)+q.preservedSkips(t.Name) != len(q.Agents) {
			return fmt.Errorf("%s: incomplete agent review", t.Name)
		}
		if !q.Withheld(t.Name, true) && !q.Withheld(t.Name, false) {
			continue
		}
		if len(r.skills)+accepted == 0 {
			var names []string
			names = append(names, skipped...)
			for _, item := range r.skipped {
				names = append(names, item.Name)
			}
			for _, item := range q.Portability.Excluded {
				names = append(names, item.Name)
			}
			for _, issue := range q.Issues {
				names = append(names, issue.Path)
			}
			return fmt.Errorf("%s: all definitions withheld or incomplete (%s); no files changed", t.Name, strings.Join(names, ", "))
		}
		if q.Prune && !q.Status {
			return fmt.Errorf("%s: cannot prune while definitions are withheld or incomplete", t.Name)
		}
	}
	return nil
}
