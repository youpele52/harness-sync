package mdsource

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"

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
	result := make([]RenderedAgent, 0, len(inventory.AgentDocuments))
	for _, agent := range inventory.AgentDocuments {
		description, ok := agent.Metadata["description"].(string)
		if !ok || strings.TrimSpace(description) == "" || !ValidName(agent.Name) {
			return nil, fmt.Errorf("invalid agent identity or description")
		}
		encoded, err := json.Marshal(description)
		if err != nil {
			return nil, err
		}
		warnings := []string{"native recognition and effective permissions are not verified", source + " delegation and mention semantics are not translated"}
		for key := range agent.Metadata {
			if key != "name" && key != "description" {
				warnings = append(warnings, fmt.Sprintf("source field %q may not retain its native semantics", key))
			}
		}
		sort.Strings(warnings)
		marker := "<!-- harness-sync:managed version=2 target=opencode source=" + url.PathEscape(agent.Path) + " -->"
		content := "---\ndescription: " + string(encoded) + "\nmode: subagent\n---\n\n" + marker + "\n\n" + agent.Body
		result = append(result, RenderedAgent{Name: agent.Name, Content: content, Warnings: warnings})
	}
	return result, nil
}
