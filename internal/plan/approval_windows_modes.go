package plan

import (
	"fmt"
	"sort"
)

func canonicalWindowsModes(modes []WindowsSkillMode, destinations []Entry) ([]WindowsSkillMode, error) {
	result := make([]WindowsSkillMode, 0, len(modes))
	allowed := map[string]bool{}
	for _, destination := range destinations {
		allowed[destination.Path] = true
	}
	seen := map[string]bool{}
	for _, supplied := range modes {
		candidate, err := PreviewWindowsSkillMode(supplied.Capability)
		if err != nil {
			return nil, err
		}
		if candidate.Mode == "blocked" || candidate.Mode != supplied.Mode || supplied.ReadyForApply {
			return nil, fmt.Errorf("unverified or inconsistent Windows skill mode")
		}
		root := candidate.Capability.DestinationRoot
		key := targetPathKey(root)
		if !allowed[root] || seen[key] {
			return nil, fmt.Errorf("Windows skill mode requires a unique declared destination")
		}
		seen[key] = true
		result = append(result, candidate)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Capability.DestinationRoot < result[j].Capability.DestinationRoot
	})
	return result, nil
}
