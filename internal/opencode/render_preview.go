package opencode

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"harness-sync/internal/agentname"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/model"
)

func supportedRenderTarget(target string) bool {
	switch target {
	case "claude", "codex", "pi", "grok", "antigravity", "muse", "copilot", "devin-local", "omp":
		return true
	default:
		return false
	}
}

type RenderedAgent = model.RenderedAgent
type RenderedTarget = model.RenderedTarget

// InspectRendered inventories once and renders agents from the same in-memory
// documents. It does not inspect destinations or authorize any writes.
func InspectRendered(root string, hasBinary func(string) bool, target string) (Inventory, Portability, []RenderedAgent, error) {
	inventory, portability, results, err := InspectRenderedMany(root, hasBinary, []string{target})
	if err != nil {
		return Inventory{}, Portability{}, nil, err
	}
	return inventory, portability, results[0].Agents, nil
}

// InspectRenderedMany reads source definitions once and renders requested
// targets in deterministic order. It does not validate native recognition.
func InspectRenderedMany(root string, hasBinary func(string) bool, targets []string) (Inventory, Portability, []RenderedTarget, error) {
	if len(targets) == 0 {
		return Inventory{}, Portability{}, nil, fmt.Errorf("at least one render target is required")
	}
	return InspectFiltered(root, hasBinary, targets, nil, nil)
}

// InspectFiltered also takes naming hints, keyed by render target.
func InspectFiltered(root string, hasBinary func(string) bool, targets []string, skip mdsource.SkipManaged, hints map[string]agentname.Hints) (Inventory, Portability, []RenderedTarget, error) {
	ordered := append([]string{}, targets...)
	sort.Strings(ordered)
	results := make([]RenderedTarget, 0, len(ordered))
	for i, target := range ordered {
		if !supportedRenderTarget(target) {
			return Inventory{}, Portability{}, nil, fmt.Errorf("unsupported render target %q", target)
		}
		if i > 0 && ordered[i-1] == target {
			return Inventory{}, Portability{}, nil, fmt.Errorf("duplicate render target %q", target)
		}
		results = append(results, RenderedTarget{Target: target, Agents: []RenderedAgent{}})
	}
	var skillTexts, agentTexts map[string]string
	var limits []string
	inventory, portability, err := inspect(root, hasBinary, skip, func(skills, agents []document, skipped []string) error {
		skillTexts, agentTexts = texts(skills), texts(agents)
		names := names(agents)
		if len(agents) > 0 {
			limits = agents[0].base.limits()
		}
		for i := range results {
			target := results[i].Target
			hint := hints[target]
			if target == "grok" {
				// MCP access depends on both layers, not on the delegation graph.
				for _, agent := range agents {
					if agentPolicy(mdsource.PolicyTargetFor(target), agent.base, agent.own, nil).NoMCP {
						hint.Skipped = append(hint.Skipped, agent.name)
					}
				}
			}
			hint.Occupied = append(append([]string{}, hint.Occupied...), skipped...)
			changed := agentname.Table(nil).Assign(target, agentname.Agent, names, hint)
			for _, agent := range agents {
				if slices.Contains(hint.Skipped, agent.name) {
					results[i].Skipped = append(results[i].Skipped, agent.name)
					continue
				}
				content, policy, err := renderAssigned(agent, names, target, changed, hint.Skipped...)
				if err != nil {
					return fmt.Errorf("render %s for %s: %w", agent.name, target, err)
				}
				rendered := RenderedAgent{Name: assignedName(changed, agent.name), Content: content, Warnings: renderWarnings(agent, target, policy)}
				if rendered.Name != agent.name {
					rendered.SourceName = agent.name
				}
				if len(changed) > 0 {
					description, _ := agent.metadata["description"].(string)
					body, err := rewriteReferences(agent.body, names, changed)
					if err != nil {
						return err
					}
					if warning := agentname.MentionWarning(agent.name, changed, description, body); warning != "" {
						rendered.Warnings = append(rendered.Warnings, warning)
						sort.Strings(rendered.Warnings)
					}
				}
				results[i].Agents = append(results[i].Agents, rendered)
			}
		}
		return nil
	})
	if err != nil {
		return Inventory{}, Portability{}, nil, err
	}
	inventory.SkillTexts, inventory.AgentTexts, inventory.ConfigLimits = skillTexts, agentTexts, limits
	return inventory, portability, results, nil
}

func renderWarnings(agent document, target string, policy mdsource.Policy) []string {
	warnings := append([]string{"native recognition and effective permissions are not verified"}, policy.AgentWarnings(agent.name)...)
	if strings.Contains(agent.source, "%23agents.") {
		warnings = append(warnings, "inline profile is interpreted as a V2-shaped candidate; native OpenCode major is not verified")
	} else if strings.Contains(agent.source, "%23agent.") || strings.Contains(agent.source, "%23mode.") {
		warnings = append(warnings, "inline profile is interpreted as a V1-shaped candidate; native OpenCode major is not verified")
		if _, exists := agent.metadata["name"]; exists {
			warnings = append(warnings, "V1 inline name is ignored in favor of the config key")
		}
	}
	if target == "pi" {
		warnings = append(warnings, "Pi extension loading and delegation are not verified")
	}
	if target == "devin-local" {
		warnings = append(warnings, "Devin Local Desktop recognition is not verified")
	}
	for key := range agent.metadata {
		if key != "name" && key != "description" && !slices.Contains(policy.Translated, key) {
			warnings = append(warnings, fmt.Sprintf("source field %q may not retain its native semantics", key))
		}
	}
	sort.Strings(warnings)
	return warnings
}
