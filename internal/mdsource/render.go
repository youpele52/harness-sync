package mdsource

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"slices"
	"sort"
	"strings"

	"harness-sync/internal/agentname"
	"harness-sync/internal/model"
)

type RenderedAgent = model.RenderedAgent

// RenderOpenCode illustrates a native Markdown profile from the same inventory.
// It is not a target plan, a permission-preserving translation, or proof of
// native recognition. The generated marker is not an ownership record.
func RenderOpenCode(inventory Inventory, source string) ([]RenderedAgent, error) {
	if source == "" {
		return nil, fmt.Errorf("source label is required")
	}
	return RenderNamedTarget(inventory, RenderOptions{Label: source, Target: "opencode"})
}

func renderOpenCodeAgent(agent AgentDocument, description, source string) (string, []string) {
	encoded, _ := json.Marshal(description)
	warnings := []string{"native recognition and effective permissions are not verified", source + " delegation and mention semantics are not translated"}
	for key := range agent.Metadata {
		if key != "name" && key != "description" {
			warnings = append(warnings, fmt.Sprintf("source field %q may not retain its native semantics", key))
		}
	}
	marker := "<!-- harness-sync:managed version=2 target=opencode source=" + url.PathEscape(agent.Path) + " -->"
	return "---\ndescription: " + string(encoded) + "\nmode: subagent\n---\n\n" + marker + "\n\n" + agent.Body, warnings
}

// RenderOptions identifies the source harness, so its access rules can be
// mapped. An unknown SourceID never grants access from a restricted agent.
type RenderOptions struct {
	SourceID, Label, Target string
	Hints                   agentname.Hints
}

// RenderNamedTarget renders every agent under the name the target allows.
func RenderNamedTarget(inventory Inventory, o RenderOptions) ([]RenderedAgent, error) {
	if o.Label == "" || !SupportedRenderTarget(o.Target) {
		return nil, fmt.Errorf("unsupported source or target rendering")
	}
	names := make([]string, 0, len(inventory.AgentDocuments))
	for _, agent := range inventory.AgentDocuments {
		names = append(names, agent.Name)
	}
	o.Hints.Occupied = append(skippedAgents(inventory.Issues), o.Hints.Occupied...)
	changed := agentname.Table(nil).Assign(o.Target, agentname.Agent, names, o.Hints)
	spawns := func(wanted []string) (assigned, unknown []string) {
		known := map[string]string{}
		for _, name := range names {
			known[name] = name
		}
		for name, next := range changed {
			known[name] = next
		}
		for _, name := range o.Hints.Skipped {
			delete(known, name)
		}
		seen := map[string]bool{}
		for _, name := range wanted {
			if seen[name] {
				continue
			}
			seen[name] = true
			if next := known[name]; next != "" {
				assigned = append(assigned, next)
			} else {
				unknown = append(unknown, name)
			}
		}
		sort.Strings(assigned)
		return assigned, unknown
	}
	result := make([]RenderedAgent, 0, len(inventory.AgentDocuments))
	for _, agent := range inventory.AgentDocuments {
		if SkillsOnly(o.Target) || slices.Contains(o.Hints.Skipped, agent.Name) {
			continue
		}
		description, ok := agent.Metadata["description"].(string)
		if !ok || strings.TrimSpace(description) == "" || !ValidName(agent.Name) {
			return nil, fmt.Errorf("invalid agent identity or description")
		}
		rendered := RenderedAgent{Name: agent.Name}
		if next := changed[agent.Name]; next != "" {
			rendered.Name, rendered.SourceName = next, agent.Name
		}
		switch o.Target {
		case "opencode":
			rendered.Content, rendered.Warnings = renderOpenCodeAgent(agent, description, o.Label)
		default:
			if target := PolicyTargetFor(o.Target); target != nil {
				rendered.Content, rendered.Warnings = renderPolicyAgent(agent, rendered.Name, description, o, target, spawns)
				break
			}
			rendered.Content, rendered.Warnings = renderTargetAgent(agent, rendered.Name, description, o.Label, o.Target)
		}
		if warning := agentname.MentionWarning(agent.Name, changed, description, agent.Body); warning != "" {
			rendered.Warnings = append(rendered.Warnings, warning)
		}
		sort.Strings(rendered.Warnings)
		result = append(result, rendered)
	}
	return result, nil
}

func renderPolicyAgent(agent AgentDocument, name, description string, o RenderOptions, target *PolicyTarget, spawns spawnNames) (string, []string) {
	policy := sourcePolicy(target, o.SourceID, agent.Metadata, spawns)
	translated := map[string]bool{"name": true, "description": true}
	for _, field := range policy.Translated {
		translated[field] = true
	}
	warnings := []string{"native recognition and effective permissions are not verified", o.Label + " tool policy and delegation semantics are not translated; target defaults may differ"}
	for key := range agent.Metadata {
		if !translated[key] {
			warnings = append(warnings, fmt.Sprintf("source field %q is not translated", key))
		} else if key != "name" && key != "description" {
			warnings[1] = o.Label + " delegation semantics in the prompt are not translated"
		}
	}
	marker := "<!-- harness-sync:managed version=2 target=" + o.Target + " source=" + url.PathEscape(agent.Path) + " -->"
	content := target.Render(name, description, &policy) + "\n" + marker + "\n\n" + strings.TrimRight(agent.Body, "\r\n") + "\n"
	return content, append(warnings, policy.AgentWarnings(agent.Name)...)
}

// skippedAgents keeps names stable while a definition is temporarily invalid.
func skippedAgents(issues []Issue) []string {
	var names []string
	for _, issue := range issues {
		names = append(names, issue.Names...)
		file, ok := strings.CutPrefix(issue.Path, "agents/")
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(file, "/") // a Devin profile directory
		name = strings.TrimSuffix(name, path.Ext(name))
		names = append(names, strings.TrimSuffix(name, ".agent"))
	}
	return names
}
