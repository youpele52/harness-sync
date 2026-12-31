package plan

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// PreviewSourceTransition compares resolved paths and observed root identities.
// A matching read-only observation never authorizes a source switch or apply.
func PreviewSourceTransition(lastApplied, selected string, previous, current []state.SourceRoot) (SourceTransition, error) {
	if _, err := state.ResolveSource(state.Preference{Version: 1, Source: selected}, ""); err != nil {
		return SourceTransition{}, err
	}
	currentRoots, err := transitionRoots(current, false)
	if err != nil {
		return SourceTransition{}, err
	}
	transition := SourceTransition{Selected: selected, LastApplied: lastApplied, CurrentRoots: append([]state.SourceRoot{}, current...)}
	if lastApplied == "" {
		if len(previous) != 0 {
			return SourceTransition{}, fmt.Errorf("source roots exist without a last-applied source")
		}
		transition.State = "not_previously_applied"
		transition.Reason = "no last-applied source is recorded; source promotion and apply authorization remain unverified"
		return transition, nil
	}
	// The previous source may be a harness hs no longer supports.
	if !state.Known(lastApplied) {
		return SourceTransition{}, fmt.Errorf("unknown last-applied source %q", lastApplied)
	}
	previousRoots, err := transitionRoots(previous, true)
	if err != nil {
		return SourceTransition{}, err
	}
	changed, unknown := lastApplied != selected || len(previousRoots) != len(currentRoots), false
	for path, oldIdentity := range previousRoots {
		newIdentity, found := currentRoots[path]
		if !found {
			changed = true
			continue
		}
		if newIdentity == "" {
			unknown = true
		} else if !securefs.SameObject(oldIdentity, newIdentity) {
			changed = true
		}
	}
	switch {
	case changed:
		transition.State, transition.RequiresReviewedPlan = "changed", true
		transition.Reason = "selected source, resolved roots or root identities differ from last apply; a reviewed plan ID is required before any source switch"
	case unknown:
		transition.State, transition.RequiresReviewedPlan = "identity_unverified", true
		transition.Reason = "source root identity is unavailable; source switching must fail closed until verified"
	default:
		transition.State = "identity_matches"
		transition.Reason = "root identities match this unlocked observation; revalidation under lock, source promotion and apply authorization remain required"
	}
	return transition, nil
}

func transitionRoots(roots []state.SourceRoot, requireIdentity bool) (map[string]string, error) {
	if len(roots) == 0 {
		return nil, fmt.Errorf("source roots are required")
	}
	result := make(map[string]string, len(roots))
	for _, root := range roots {
		if !filepath.IsAbs(root.Path) || filepath.Clean(root.Path) != root.Path || (requireIdentity && root.Identity == "") {
			return nil, fmt.Errorf("invalid source root or identity")
		}
		resolved, err := ResolvePath(root.Path)
		if err != nil {
			return nil, err
		}
		key := transitionPathKey(resolved)
		if existing, exists := result[key]; exists {
			if existing != "" && root.Identity != "" && existing != root.Identity {
				return nil, fmt.Errorf("aliased source root identities disagree: %s", root.Path)
			}
			if existing == "" || root.Identity == "" {
				result[key] = ""
			}
			continue
		}
		result[key] = root.Identity
	}
	return result, nil
}

func transitionPathKey(name string) string {
	if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
		return strings.ToLower(name)
	}
	return name
}
