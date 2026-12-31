package opencode

import (
	"slices"

	"harness-sync/internal/mdsource"
)

// limits names the fields that deny, ask about or restrict anything.
func (l permissionLayer) limits() []string {
	var names []string
	denies := func(rules map[string]access) bool {
		for _, rule := range rules {
			if !rule.allow {
				return true
			}
		}
		return false
	}
	for i, field := range l.read().fields {
		if field.global != nil && !field.global.allow || len(field.partial) > 0 || denies(field.specific) || denies(field.mcp) {
			names = append(names, permissionFields[i])
		}
	}
	return names
}

func (r *resolver) warn(t *mdsource.PolicyTarget, p *mdsource.Policy) {
	if len(r.unclear) > 0 {
		message := t.Name + " cannot express the ask, pattern or unrecognised rules for " + quoteSet(r.unclear)
		if t.AdvisoryDelegation {
			p.Warn(message + "; these rules grant no direct tools and cannot block delegation")
		} else {
			p.Reduce(message + ", so they are denied there")
		}
	}
	if len(r.ignored) > 0 {
		p.Reduce("a global denial overrides what `tools` allows for " + quoteSet(r.ignored))
	}
}

// extraTools grants to-do lists and questions only where the source names them.
// A target without such a tool gets a warning instead.
func extraTools(t *mdsource.PolicyTarget, p *mdsource.Policy, r *resolver, tools map[string]bool) {
	var dropped []string
	for _, item := range []struct{ action, tool string }{{"todowrite", "todo"}, {"todoread", "todo"}, {"question", "ask"}} {
		granted, _ := r.decide(item.action, false)
		switch {
		case !granted:
		case slices.Contains(t.Lacks, item.tool), item.action == "todoread" && !tools["todo"]:
			dropped = append(dropped, item.action)
		default:
			tools[item.tool] = true
		}
	}
	if len(dropped) > 0 {
		p.Reduce(t.Name + " cannot match " + mdsource.QuoteNames(dropped) + ", so they were left out")
	}
}
