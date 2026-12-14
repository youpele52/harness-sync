package inspection

import (
	"fmt"
	"os"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
)

// inspectTargetRoots never creates state. Missing state is treated as an
// incomplete, non-authorizing observation rather than an initialized manifest.
func inspectTargetRoots(statePath string, targets []*os.Root, sources []string, desired []plan.DesiredOutput, protected []plan.ProtectedOutput, scopes []plan.TargetOutputScope, prune bool) (plan.TargetInspection, error) {
	if len(scopes) == 0 {
		return plan.TargetInspection{}, fmt.Errorf("declared output scopes are required")
	}
	root, err := securefs.OpenRoot(statePath)
	if os.IsNotExist(err) {
		return plan.InspectExistingTargetsWithoutState(statePath, targets, sources, desired, protected, scopes, prune)
	}
	if err != nil {
		return plan.TargetInspection{}, fmt.Errorf("state root: %w", err)
	}
	defer root.Close()
	return plan.InspectExistingTargetsProtected(root, targets, sources, desired, protected, scopes, prune, false)
}
