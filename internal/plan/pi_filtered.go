package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// inspectPiFilteredView is deliberately read-only. A matching link or directory
// is not adopted, and foreign entries block the entire prospective plan.
func inspectPiFilteredView(statePath, piRoot string, stateRoot *os.Root, manifest *state.Manifest, sourceSkills string, portable, excluded []string, prune, skipUnrequested bool) (PiFilteredViewInspection, error) {
	view := PiFilteredViewPath(statePath, piRoot)
	if prune && skipUnrequested {
		return PiFilteredViewInspection{}, fmt.Errorf("cannot inspect filtered-view prune while source promotion is unverified")
	}
	result := PiFilteredViewInspection{Path: view, Source: sourceSkills, Directories: []DirectoryIntent{}, DirectoryRecordMatches: []TargetPath{}, Excluded: append([]string{}, excluded...), Warning: "candidate only; filtered-view ownership, journal, source promotion, Pi symlink recognition, and apply authorization are not established; other Pi discovery roots and user-configured paths are not fully inspected"}
	sort.Strings(result.Excluded)
	seen := map[string]bool{}
	for _, name := range append(append([]string{}, portable...), result.Excluded...) {
		if !portableName.MatchString(name) || seen[name] {
			return result, fmt.Errorf("invalid or duplicate Pi skill classification: %q", name)
		}
		seen[name] = true
	}
	parentPath := filepath.Dir(view)
	sharedPath := filepath.Join(statePath, "pi-filtered")
	if err := CheckOverlap(sourceSkills, []string{sharedPath}); err != nil {
		return result, err
	}
	owned := map[string]state.OwnedEntry{}
	if manifest != nil {
		for _, entry := range manifest.Entries {
			key := targetPathKey(entry.Destination)
			if key == targetPathKey(sharedPath) || key == targetPathKey(parentPath) || key == targetPathKey(view) || contains(targetPathKey(view), key) {
				if key == targetPathKey(sharedPath) && entry.Destination != sharedPath || key == targetPathKey(parentPath) && entry.Destination != parentPath || key == targetPathKey(view) && entry.Destination != view {
					return result, fmt.Errorf("filtered view ownership path alias is ambiguous")
				}
				if _, duplicate := owned[key]; duplicate {
					return result, fmt.Errorf("duplicate filtered view ownership")
				}
				owned[key] = entry
			}
		}
	}
	if len(portable) == 0 && (len(owned) == 0 || (len(owned) == 1 && owned[targetPathKey(sharedPath)].Destination == sharedPath)) {
		result.Intents = IntentPreview{Operations: []Intent{}, Unchanged: []string{}, Stale: []string{}, Conflicts: []IntentConflict{}}
		return result, nil
	}
	conflicts := []IntentConflict{}
	dirExists := true
	viewIdentity := ""
	for _, directory := range []string{sharedPath, parentPath, view} {
		observation := ObservedOutput{}
		if stateRoot != nil && dirExists {
			relative, err := filepath.Rel(statePath, directory)
			if err != nil {
				return result, err
			}
			observation, err = ObserveDestination(stateRoot, filepath.ToSlash(relative), false)
			if err != nil {
				return result, err
			}
		}
		if directory == view && observation.Exists {
			viewIdentity = observation.Object.Identity
		}
		if observation.Exists && observation.Object.Kind != "directory" {
			conflicts = append(conflicts, IntentConflict{Target: "pi", Destination: directory, Reason: "filtered-view path is not a real directory"})
			result.Intents = IntentPreview{Operations: []Intent{}, Unchanged: []string{}, Stale: []string{}, Conflicts: conflicts, Blocked: true}
			return result, nil
		}
		record, hasOwner := owned[targetPathKey(directory)]
		if !observation.Exists {
			dirExists = false
			if hasOwner {
				conflicts = append(conflicts, IntentConflict{Target: "pi", Destination: directory, Reason: "owned filtered-view directory is missing"})
			} else {
				result.Directories = append(result.Directories, DirectoryIntent{Target: "pi", Destination: directory, Precondition: "absent"})
			}
		} else if !hasOwner || record.Kind != "directory" || !state.MatchesOwned(&record, observation.Object) {
			conflicts = append(conflicts, IntentConflict{Target: "pi", Destination: directory, Reason: "filtered-view directory is unowned or identity has drifted"})
		} else {
			result.DirectoryRecordMatches = append(result.DirectoryRecordMatches, TargetPath{Target: "pi", Path: directory})
		}
	}
	desired, err := SkillLinkIntents(sourceSkills, view, portable)
	if err != nil {
		return result, err
	}
	wanted := map[string]string{}
	for _, item := range desired {
		wanted[targetPathKey(item.Destination)] = item.Destination
	}
	var records, unrequested []state.OwnedEntry
	for _, record := range owned {
		if record.Destination == sharedPath || record.Destination == parentPath || record.Destination == view {
			continue
		}
		if filepath.Dir(record.Destination) != view || record.Kind != "link" || !portableName.MatchString(filepath.Base(record.Destination)) {
			conflicts = append(conflicts, IntentConflict{Target: "pi", Destination: record.Destination, Reason: "unsupported ownership entry inside filtered view"})
			continue
		}
		if skipUnrequested && wanted[targetPathKey(record.Destination)] == "" {
			unrequested = append(unrequested, record)
			continue
		}
		records = append(records, record)
	}
	observed := map[string]ObservedOutput{}
	for _, item := range desired {
		observed[item.Destination] = ObservedOutput{}
	}
	for _, record := range records {
		observed[record.Destination] = ObservedOutput{}
	}
	if dirExists && stateRoot != nil {
		if err := observePiFilteredEntries(stateRoot, statePath, view, viewIdentity, wanted, owned, observed, &conflicts); err != nil {
			return result, err
		}
	}
	for _, record := range unrequested {
		if actual := observed[record.Destination]; actual.Exists {
			reason := "unrequested owned filtered-view entry remains visible and is preserved because source promotion is unverified"
			if !state.MatchesOwned(&record, actual.Object) {
				reason = "unrequested filtered-view ownership has drifted; the object is preserved"
			}
			conflicts = append(conflicts, IntentConflict{Target: "pi", Destination: record.Destination, Reason: reason})
		}
	}
	result.Intents, err = BuildIntents(desired, records, observed, prune, true)
	if err != nil {
		return result, err
	}
	for i := range result.Intents.Operations {
		result.Intents.Operations[i].Target = "pi"
		if result.Intents.Operations[i].Action == "update" || result.Intents.Operations[i].Action == "remove" {
			result.Intents.Operations[i].RequiresReviewedPlan = true
			result.Intents.RequiresReviewedPlan = true
		}
	}
	for i := range result.Intents.Conflicts {
		result.Intents.Conflicts[i].Target = "pi"
	}
	if !prune {
		for _, stale := range result.Intents.Stale {
			if observed[stale].Exists {
				conflicts = append(conflicts, IntentConflict{Target: "pi", Destination: stale, Reason: "stale filtered-view entry would remain visible; reviewed prune is required"})
			}
		}
	}
	result.Intents.Conflicts = append(result.Intents.Conflicts, conflicts...)
	sort.Slice(result.Intents.Conflicts, func(i, j int) bool {
		return result.Intents.Conflicts[i].Destination < result.Intents.Conflicts[j].Destination
	})
	result.Intents.Blocked = len(result.Intents.Conflicts) > 0
	return result, nil
}

func observePiFilteredEntries(root *os.Root, statePath, view, expectedIdentity string, wanted map[string]string, owned map[string]state.OwnedEntry, observed map[string]ObservedOutput, conflicts *[]IntentConflict) error {
	relative, err := filepath.Rel(statePath, view)
	if err != nil {
		return err
	}
	entry, err := securefs.OpenSnapshotEntry(root, filepath.ToSlash(relative), true)
	if err != nil {
		return err
	}
	defer entry.Close()
	identity, err := entry.Identity()
	if err != nil || identity == "" || identity != expectedIdentity {
		return fmt.Errorf("filtered view changed while opening")
	}
	children, err := entry.File().ReadDir(-1)
	if err != nil {
		return err
	}
	for _, child := range children {
		destination := filepath.Join(view, child.Name())
		key := targetPathKey(destination)
		record, hasOwner := owned[key]
		if hasOwner && record.Destination != destination {
			return fmt.Errorf("filtered view child ownership alias is ambiguous")
		}
		wantedPath, isWanted := wanted[key]
		if isWanted && wantedPath != destination {
			return fmt.Errorf("filtered view child case alias is ambiguous")
		}
		if !isWanted && !hasOwner {
			*conflicts = append(*conflicts, IntentConflict{Target: "pi", Destination: destination, Reason: "foreign entry in filtered view could be discovered by Pi"})
			continue
		}
		rel, err := filepath.Rel(statePath, destination)
		if err != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return fmt.Errorf("filtered view child escaped state root")
		}
		value, err := ObserveDestination(root, filepath.ToSlash(rel), false)
		if err != nil {
			return err
		}
		observed[destination] = value
	}
	return entry.Finish()
}
