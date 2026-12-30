package cli

import (
	"path/filepath"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/syncer"
)

// nameHints reads import receipts so an import rename stays inside omp and an
// item's original is never renamed next to itself. Keys are render targets.
func nameHints(stateRoot, source, root string, targets []targetSpec, renderers []string) (map[string]agentname.Hints, error) {
	needed := source == "omp"
	for _, target := range targets {
		needed = needed || target.Name == "omp"
	}
	if !needed || stateRoot == "" || len(renderers) == 0 {
		return nil, nil
	}
	m, err := savedManifest(stateRoot)
	if m == nil || err != nil {
		return nil, err
	}
	original := map[string]string{}
	for _, record := range m.Imports {
		if record.Into == source && record.OriginalName != "" && record.Output.Kind == "file" && pathKey(filepath.Dir(record.Output.Destination)) == pathKey(filepath.Join(root, "agents")) {
			original[record.Name] = record.OriginalName
		}
	}
	hints := map[string]agentname.Hints{}
	for _, renderer := range renderers {
		hints[renderer] = agentname.Hints{Original: original}
	}
	for _, target := range targets {
		hints[inspection.Renderer(target.Name)] = agentname.Hints{Original: original, Keep: syncer.PreservedOrigins(m.Imports, source, target, "file")}
	}
	return hints, nil
}
