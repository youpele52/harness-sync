package inspection

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"

	"harness-sync/internal/model"
	"harness-sync/internal/plan"
)

// Copilot accepts both .md and .agent.md. Never plan a second profile with the
// same name when the alternate form exists, regardless of matching content.
func inspectCopilotAliases(target *os.Root, rendered []model.RenderedAgent, inspection *plan.TargetInspection) error {
	for _, agent := range rendered {
		relative := path.Join("agents", agent.Name+".md")
		missing, err := plan.MissingParents(target, relative)
		if err != nil {
			return fmt.Errorf("inspect Copilot alternate agent parent: %w", err)
		}
		if len(missing) != 0 {
			continue
		}
		observed, err := plan.ObserveDestination(target, relative, false)
		if err != nil {
			return fmt.Errorf("inspect Copilot alternate agent: %w", err)
		}
		if observed.Exists {
			inspection.Intents.Conflicts = append(inspection.Intents.Conflicts, plan.IntentConflict{Target: "copilot", Destination: filepath.Join(target.Name(), filepath.FromSlash(relative)), Reason: "alternate Copilot agent form exists; same-name precedence and ownership require review"})
		}
	}
	sort.Slice(inspection.Intents.Conflicts, func(i, j int) bool {
		return inspection.Intents.Conflicts[i].Destination < inspection.Intents.Conflicts[j].Destination
	})
	inspection.Intents.Blocked = len(inspection.Intents.Conflicts) > 0
	return nil
}
