package mdsource

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// RenderTarget creates illustrative output from already-inspected definitions.
// It does not establish recognition, effective permissions, or write consent.
func RenderTarget(inventory Inventory, source, target string) ([]RenderedAgent, error) {
	if target == "opencode" {
		return RenderOpenCode(inventory, source)
	}
	if source == "" || !SupportedRenderTarget(target) {
		return nil, fmt.Errorf("unsupported source or target rendering")
	}
	result := make([]RenderedAgent, 0, len(inventory.AgentDocuments))
	for _, agent := range inventory.AgentDocuments {
		description, ok := agent.Metadata["description"].(string)
		if !ok || strings.TrimSpace(description) == "" || !ValidName(agent.Name) {
			return nil, fmt.Errorf("invalid agent identity or description")
		}
		nameJSON, _ := json.Marshal(agent.Name)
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
		sort.Strings(warnings)
		marker := "harness-sync:managed version=2 target=" + target + " source=" + url.PathEscape(agent.Path)
		var content string
		if target == "codex" {
			bodyJSON, _ := json.Marshal(body)
			content = "# " + marker + "\nname = " + string(nameJSON) + "\ndescription = " + string(descriptionJSON) + "\ndeveloper_instructions = " + string(bodyJSON) + "\n"
		} else {
			content = "---\nname: " + string(nameJSON) + "\ndescription: " + string(descriptionJSON) + "\n---\n\n<!-- " + marker + " -->\n\n" + body
		}
		result = append(result, RenderedAgent{Name: agent.Name, Content: content, Warnings: warnings})
	}
	return result, nil
}

func SupportedRenderTarget(target string) bool {
	switch target {
	case "opencode", "claude", "codex", "pi", "cursor", "gemini", "copilot", "devin-local":
		return true
	default:
		return false
	}
}
