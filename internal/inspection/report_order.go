package inspection

import (
	"slices"
	"sort"

	"harness-sync/internal/plan"
)

func normalizeTargetReport(inspection *plan.TargetInspection) {
	sort.Slice(inspection.Intents.Conflicts, func(i, j int) bool {
		a, b := inspection.Intents.Conflicts[i], inspection.Intents.Conflicts[j]
		if a.Destination != b.Destination {
			return a.Destination < b.Destination
		}
		return a.Reason < b.Reason
	})
	sort.Strings(inspection.Warnings)
	inspection.Warnings = slices.Compact(inspection.Warnings)
	sort.Slice(inspection.Skipped, func(i, j int) bool {
		a, b := inspection.Skipped[i], inspection.Skipped[j]
		if a.Target != b.Target {
			return a.Target < b.Target
		}
		if a.Artifact != b.Artifact {
			return a.Artifact < b.Artifact
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Reason < b.Reason
	})
}

// Status never declares overall health on a restricted snapshot.
func Status(p *plan.TargetInspection, checkDrift bool) (string, int) {
	if p.Intents.Blocked {
		return "conflict", 3
	}
	changed := p.SourceTransition != nil && p.SourceTransition.State == "changed"
	settings := p.PiSettings != nil && (p.PiSettings.Action == "insert" || p.PiSettings.Action == "replace")
	if checkDrift && (changed || settings || len(p.Directories) > 0 || len(p.Intents.Operations) > 0 || len(p.Intents.Stale) > 0) {
		return "drift", 3
	}
	return "incomplete", 0
}
