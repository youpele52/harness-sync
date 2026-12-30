// Package native inventories restricted user-scope Markdown source candidates.
// These readers do not establish installation or native recognition.
package native

import (
	"fmt"

	"harness-sync/internal/mdsource"
	"harness-sync/internal/pathcheck"
)

type Inventory struct {
	Harness string `json:"harness"`
	mdsource.Inventory
}

func Inspect(harness, root string) (Inventory, error) {
	return InspectFiltered(harness, root, nil)
}
func InspectFiltered(harness, root string, skip mdsource.SkipManaged) (Inventory, error) {
	options := mdsource.Options{IncludeAgents: true, Skip: skip}
	var warning string
	switch harness {
	case "cursor":
		warning = "Cursor home agents are an editor surface; Cursor CLI does not load them, and editor recognition is not verified"
	case "gemini":
		options.RequireAgentName = true
		options.RejectNonlocalAgent = true
		warning = "Gemini agent feature enablement and native recognition are not verified"
	case "copilot":
		options.CopilotAgentSuffix = true
		warning = "standalone Copilot CLI identity, native recognition and nested agent profiles are not verified"
	case "devin-local":
		if err := pathcheck.RejectLegacyDevinRoot(root); err != nil {
			return Inventory{}, err
		}
		options.DevinProfileDirs = true
		warning = "current Devin Local Desktop identity, directory-profile precedence and native recognition are not verified"
	case "omp":
		options.RequireAgentName = true
		warning = "omp native recognition and settings that hide skills or agents are not verified"
	default:
		return Inventory{}, fmt.Errorf("unsupported Markdown source %q", harness)
	}
	result, err := mdsource.Inspect(root, options)
	if err != nil {
		return Inventory{}, err
	}
	result.Warnings = append(result.Warnings, warning, "selected root and override discovery semantics have not been verified against a pinned harness")
	return Inventory{Harness: harness, Inventory: result}, nil
}
