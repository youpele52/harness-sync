package mdsource

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// RenderTarget creates illustrative output from already-inspected definitions.
// It does not establish recognition, effective permissions, or write consent.
func RenderTarget(inventory Inventory, source, target string) ([]RenderedAgent, error) {
	if target == "opencode" {
		return RenderOpenCode(inventory, source)
	}
	return RenderNamedTarget(inventory, RenderOptions{Label: source, Target: target})
}

func renderTargetAgent(agent AgentDocument, name, description, source, target string) (string, []string) {
	nameJSON, _ := json.Marshal(name)
	descriptionJSON, _ := json.Marshal(description)
	body := strings.TrimRight(agent.Body, "\r\n") + "\n"
	warnings := []string{"native recognition and effective permissions are not verified", source + " tool policy and delegation semantics are not translated; target defaults may differ"}
	for key := range agent.Metadata {
		if key != "name" && key != "description" {
			warnings = append(warnings, fmt.Sprintf("source field %q is not translated", key))
		}
	}
	if target == "pi" {
		warnings = append(warnings, "Pi extension loading and delegation are not verified")
	}
	if target == "cursor" {
		warnings = append(warnings, "Cursor CLI does not load user-scope agents")
	}
	marker := "harness-sync:managed version=2 target=" + target + " source=" + url.PathEscape(agent.Path)
	if target == "codex" {
		bodyJSON, _ := json.Marshal(body)
		return "# " + marker + "\nname = " + string(nameJSON) + "\ndescription = " + string(descriptionJSON) + "\ndeveloper_instructions = " + string(bodyJSON) + "\n", warnings
	}
	return "---\nname: " + string(nameJSON) + "\ndescription: " + string(descriptionJSON) + "\n---\n\n<!-- " + marker + " -->\n\n" + body, warnings
}

func SupportedRenderTarget(target string) bool {
	switch target {
	case "opencode", "claude", "codex", "pi", "cursor", "gemini", "copilot", "devin-local", "omp":
		return true
	default:
		return false
	}
}
