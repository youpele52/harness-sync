package mdsource

import (
	"bytes"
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
	result, err := RenderNamedTarget(inventory, RenderOptions{Label: source, Target: "opencode"})
	return result.Agents, err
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
func RenderNamedTarget(inventory Inventory, o RenderOptions) (model.RenderedTarget, error) {
	result := model.RenderedTarget{Target: o.Target, Agents: []RenderedAgent{}}
	if o.Label == "" || !SupportedRenderTarget(o.Target) {
		return result, fmt.Errorf("unsupported source or target rendering")
	}
	if o.SourceID == "" && model.OfflineAdapter(o.Label) {
		o.SourceID = o.Label
	}
	offline := model.OfflineAdapter(o.SourceID) || model.OfflineAdapter(o.Target)
	o.Hints.Occupied = append(skippedAgents(inventory.Issues, o.SourceID), o.Hints.Occupied...)
	names := make([]string, 0, len(inventory.AgentDocuments))
	for _, agent := range inventory.AgentDocuments {
		if offline && (slices.Contains(o.Hints.Skipped, agent.Name) || !offlineEligible(o, agent)) {
			result.Skipped = append(result.Skipped, agent.Name)
			continue
		}
		names = append(names, agent.Name)
	}
	o.Hints.Occupied = append(o.Hints.Occupied, result.Skipped...)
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
	// Resolve exclusions before delegation, including a helper listed after its caller.
	var policies []Policy
	if o.Target == "grok" && !offline {
		policies = make([]Policy, len(names))
		for i, agent := range inventory.AgentDocuments {
			policies[i] = sourcePolicy(&grokTarget, o.SourceID, agent.Metadata, spawns)
			if policies[i].NoMCP {
				o.Hints.Skipped = append(o.Hints.Skipped, agent.Name)
			}
		}
	}
	// Offline skips follow document order; avoid scanning the whole list
	// for every document when a destination cannot take any of them.
	pending := result.Skipped
	for i, agent := range inventory.AgentDocuments {
		if len(pending) > 0 && pending[0] == agent.Name {
			pending = pending[1:]
			continue
		}
		if !offline && slices.Contains(o.Hints.Skipped, agent.Name) {
			result.Skipped = append(result.Skipped, agent.Name)
			continue
		}
		description, ok := agent.Metadata["description"].(string)
		if !ok || strings.TrimSpace(description) == "" || !ValidName(agent.Name) {
			return model.RenderedTarget{}, fmt.Errorf("invalid agent identity or description")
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
				var policy Policy
				if policies == nil || len(policies[i].Spawns) > 0 && len(o.Hints.Skipped) > 0 {
					policy = sourcePolicy(target, o.SourceID, agent.Metadata, spawns)
				} else {
					policy = policies[i]
				}
				rendered.Content, rendered.Warnings = renderPolicyAgent(agent, rendered.Name, description, o, target, policy)
				break
			}
			rendered.Content, rendered.Warnings = renderTargetAgent(agent, rendered.Name, description, o.Label, o.Target)
		}
		if o.Target == "droid" {
			rendered.Warnings = append(rendered.Warnings, DroidAgentWarnings(agent.Name, description)...)
		}
		if warning := agentname.MentionWarning(agent.Name, changed, description, agent.Body); warning != "" {
			rendered.Warnings = append(rendered.Warnings, warning)
		}
		sort.Strings(rendered.Warnings)
		result.Agents = append(result.Agents, rendered)
	}
	return result, nil
}

func renderPolicyAgent(agent AgentDocument, name, description string, o RenderOptions, target *PolicyTarget, policy Policy) (string, []string) {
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
	marker := AgentMarker(o.Target, url.PathEscape(agent.Path), agent.Name)
	content := target.Render(name, description, &policy) + "\n" + marker + "\n\n" + strings.TrimRight(agent.Body, "\r\n") + "\n"
	if o.Target == "muse" && len(policy.Spawns) > 0 {
		content += "\n## Delegation guidance\n\n" + target.Delegation + QuoteNames(policy.Spawns) + ".\n"
	}
	return content, append(warnings, policy.AgentWarnings(agent.Name)...)
}

// AgentMarker retains Muse's source name because digit spelling and collision
// suffixes cannot be reversed. It is never proof of ownership.
func AgentMarker(target, source, name string) string {
	if target == "muse" {
		source += "#agent=" + name
	}
	return "<!-- harness-sync:managed version=2 target=" + target + " source=" + source + " -->"
}

// MuseSourceName reads only the generated header, not markers in a prompt.
func MuseSourceName(data []byte) string {
	_, rest, found := bytes.Cut(data, []byte("\n---\n\n"))
	if !found {
		return ""
	}
	header, _, _ := bytes.Cut(rest, []byte("\n"))
	if !bytes.HasPrefix(header, []byte("<!-- harness-sync:managed version=2 target=muse source=")) {
		return ""
	}
	source, ok := strings.CutSuffix(string(header), " -->")
	if i := strings.LastIndex(source, "#agent="); ok && i >= 0 {
		if name := source[i+len("#agent="):]; ValidName(name) {
			return name
		}
	}
	return ""
}

// skippedAgents keeps names stable while a definition is temporarily invalid.
func skippedAgents(issues []Issue, source string) []string {
	var names []string
	for _, issue := range issues {
		names = append(names, issue.Names...)
		file, ok := strings.CutPrefix(issue.Path, model.AgentDir(source)+"/")
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(file, "/") // a Devin profile directory
		name = strings.TrimSuffix(name, path.Ext(name))
		names = append(names, strings.TrimSuffix(name, ".agent"))
	}
	return names
}
