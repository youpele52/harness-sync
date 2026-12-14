package inspection

import (
	"path/filepath"

	"harness-sync/internal/plan"
	"harness-sync/internal/portability"
)

func protectedSkills(root string, excluded []portability.Exclusion) []plan.ProtectedOutput {
	result := make([]plan.ProtectedOutput, 0, len(excluded))
	for _, skill := range excluded {
		result = append(result, plan.ProtectedOutput{Destination: filepath.Join(root, skill.Name), Artifact: "skill", Name: skill.Name, Reason: skill.Reason})
	}
	return result
}
