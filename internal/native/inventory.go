// Package native inventories restricted user-scope source candidates.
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
	options := mdsource.Options{Harness: harness, IncludeAgents: true, Skip: skip}
	var warning string
	switch harness {
	case "droid":
		warning = "Factory Droid native recognition, Mission provenance, project precedence and custom droid activation are not verified"
	case "kiro":
		warning = "Kiro CLI V3 only: offline inventory does not verify the active engine, native recognition or inherited resources"
	case "grok":
		options.GrokAgentNames = true
		warning = "Grok native recognition and skills or agents from its other folders are not verified"
	case "antigravity":
		options.RequireAgentName = true
		options.AgentFolders = true
		options.RejectNonlocalAgent = true // older Gemini CLI files
		warning = "Antigravity native recognition and definitions in its other folders are not verified"
	case "muse":
		options.RequireAgentName = true
		warning = "Muse Code native recognition and definitions in its other folders are not verified"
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
