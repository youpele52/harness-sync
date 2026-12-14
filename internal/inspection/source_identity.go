package inspection

import (
	"fmt"

	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// observeSourceRoots gathers a read-only identity snapshot. Failures are
// reported as unverified rather than treated as matching a previous source.
func observeSourceRoots(paths []string) ([]state.SourceRoot, []string) {
	roots := make([]state.SourceRoot, 0, len(paths))
	warnings := []string{}
	for _, path := range paths {
		item := state.SourceRoot{Path: path}
		root, err := securefs.OpenRoot(path)
		if err == nil {
			item.Identity, err = securefs.RootIdentity(root)
			root.Close()
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("source root identity unavailable for %s: %v", path, err))
		}
		roots = append(roots, item)
	}
	return roots, warnings
}

func attachTransition(result *plan.TargetInspection, req Request) error {
	roots, warnings := observeSourceRoots(req.Roots)
	result.Warnings = append(result.Warnings, warnings...)
	transition, err := plan.PreviewSourceTransition(result.LastAppliedSource, req.Source, result.LastAppliedRoots, roots)
	if err != nil {
		return err
	}
	result.SourceTransition = &transition
	if transition.RequiresReviewedPlan {
		requireReview(&result.Intents)
		if view := result.PiFilteredView; view != nil {
			requireReview(&view.Intents)
		}
	}
	return nil
}

func requireReview(intents *plan.IntentPreview) {
	intents.RequiresReviewedPlan = true
	for i := range intents.Operations {
		intents.Operations[i].RequiresReviewedPlan = true
	}
}
