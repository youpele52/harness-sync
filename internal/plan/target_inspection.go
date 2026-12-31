package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"harness-sync/internal/pathcheck"
	"harness-sync/internal/state"
)

type TargetOutputScope struct {
	Target    string
	Root      string
	Artifact  string
	Suffix    string
	SkipStale bool
}

type ProtectedOutput struct {
	Target      string
	Destination string
	Artifact    string
	Name        string
	Reason      string
}

type PiSettingsInspection struct {
	Path                       string                  `json:"path"`
	Action                     string                  `json:"action"`
	Before                     string                  `json:"before"`
	After                      string                  `json:"after"`
	ObservedIdentity           string                  `json:"observed_identity,omitempty"`
	BeforeSHA256               string                  `json:"before_sha256,omitempty"`
	AfterSHA256                string                  `json:"after_sha256,omitempty"`
	ExistingEquivalent         bool                    `json:"existing_equivalent"`
	OwnershipRecordMatches     bool                    `json:"ownership_record_matches"`
	OwnedIndex                 *int                    `json:"owned_index,omitempty"`
	RequiresReviewedPlan       bool                    `json:"requires_reviewed_plan"`
	UntouchedEntries           []string                `json:"untouched_skill_entries"`
	UntouchedFields            []string                `json:"untouched_fields"`
	ConfiguredDiscovery        []PiConfiguredDiscovery `json:"configured_discovery,omitempty"`
	ConfiguredEntriesInspected bool                    `json:"configured_entries_inspected"`
	Reason                     string                  `json:"reason"`
}

type TargetSkipped struct {
	Target   string `json:"target,omitempty"`
	Artifact string `json:"artifact"`
	Name     string `json:"name"`
	Reason   string `json:"reason"`
}

type TargetPath struct {
	Target string `json:"target,omitempty"`
	Path   string `json:"path"`
}

type DirectoryIntent struct {
	Target       string `json:"target,omitempty"`
	Destination  string `json:"destination"`
	Precondition string `json:"precondition"`
}

type SourceTransition struct {
	Selected             string             `json:"selected"`
	LastApplied          string             `json:"last_applied"`
	CurrentRoots         []state.SourceRoot `json:"current_roots"`
	State                string             `json:"state"`
	RequiresReviewedPlan bool               `json:"requires_reviewed_plan"`
	Reason               string             `json:"reason"`
}

type TargetCapability struct {
	Target   string `json:"target,omitempty"`
	Artifact string `json:"artifact"`
	Status   string `json:"status"`
	Scope    string `json:"scope"`
	Evidence string `json:"evidence"`
}

// TargetInspection is a restricted read-only preflight, not an apply plan.
// It handles existing target roots, reports missing parent directories and
// regular/link outputs, and never creates them. It does not establish native
// capabilities, target-root creation, plan IDs, or consent.
type TargetInspection struct {
	SkillSnapshot       *SkillSnapshot            `json:"skill_snapshot,omitempty"`
	PublicationBlockers []PublicationBlocker      `json:"publication_blockers,omitempty"`
	Scope               string                    `json:"scope"`
	Target              string                    `json:"target"`
	Capabilities        []TargetCapability        `json:"capabilities"`
	Skipped             []TargetSkipped           `json:"skipped"`
	ReadyForApply       bool                      `json:"ready_for_apply"`
	PruneRequested      bool                      `json:"prune_requested"`
	PruneEffective      bool                      `json:"prune_effective"`
	ManifestGeneration  string                    `json:"manifest_generation"`
	LastAppliedSource   string                    `json:"last_applied_source"`
	LastAppliedRoots    []state.SourceRoot        `json:"last_applied_roots"`
	SourceTransition    *SourceTransition         `json:"source_transition,omitempty"`
	PiAgents            *PiAgentPreview           `json:"pi_agents,omitempty"`
	PiSettings          *PiSettingsInspection     `json:"pi_settings,omitempty"`
	PiFilteredView      *PiFilteredViewInspection `json:"pi_filtered_view,omitempty"`
	PortableSkills      []string                  `json:"portable_skills,omitempty"`
	Directories         []DirectoryIntent         `json:"directories"`
	RecordMatches       []TargetPath              `json:"record_matches"`
	StaleRecords        []TargetPath              `json:"stale_records"`
	Intents             IntentPreview             `json:"intents"`
	Warnings            []string                  `json:"warnings"`
}

// ReadyDirectories refuses directory preparation when any target conflict was
// found. It is not apply authorization and returns a detached copy.
func (p TargetInspection) ReadyDirectories() ([]DirectoryIntent, error) {
	if p.Intents.Blocked || len(p.Intents.Conflicts) != 0 {
		return nil, fmt.Errorf("conflicts block all directory preparation")
	}
	if p.Intents.RequiresReviewedPlan {
		return nil, fmt.Errorf("directory preparation requires a reviewed plan")
	}
	if !p.ReadyForApply {
		return nil, fmt.Errorf("inspection is not ready for apply")
	}
	return append([]DirectoryIntent{}, p.Directories...), nil
}

// InspectExistingTarget is the single-root form of InspectExistingTargets.
func InspectExistingTarget(stateRoot, targetRoot *os.Root, sourceRoots []string, desired []DesiredOutput, scopes []TargetOutputScope, prune, allowRetarget bool) (TargetInspection, error) {
	return InspectExistingTargets(stateRoot, []*os.Root{targetRoot}, sourceRoots, desired, scopes, prune, allowRetarget)
}

// InspectExistingTargets composes no-follow observations and one manifest read
// across independent roots without writing or adopting unowned matches. It is
// not locked or complete and cannot authorize apply. Roots must already exist.
func InspectExistingTargets(stateRoot *os.Root, targetRoots []*os.Root, sourceRoots []string, desired []DesiredOutput, scopes []TargetOutputScope, prune, allowRetarget bool) (TargetInspection, error) {
	return InspectExistingTargetsProtected(stateRoot, targetRoots, sourceRoots, desired, nil, scopes, prune, allowRetarget)
}

// InspectExistingTargetsProtected excludes explicitly skipped source artifacts
// from stale classification and pruning, while reporting each skipped item.
func InspectExistingTargetsProtected(stateRoot *os.Root, targetRoots []*os.Root, sourceRoots []string, desired []DesiredOutput, protected []ProtectedOutput, scopes []TargetOutputScope, prune, allowRetarget bool) (TargetInspection, error) {
	if stateRoot == nil {
		return TargetInspection{}, fmt.Errorf("state root is required")
	}
	manifest, err := loadInspectionManifest(stateRoot)
	if err != nil {
		return TargetInspection{}, err
	}
	return inspectExistingTargetsWithManifest(stateRoot.Name(), targetRoots, sourceRoots, desired, protected, scopes, prune, allowRetarget, manifest)
}

// InspectExistingTargetsWithoutState handles an absent state directory without
// creating it. The snapshot is unlocked, incomplete and never authorizes apply.
func InspectExistingTargetsWithoutState(statePath string, targetRoots []*os.Root, sourceRoots []string, desired []DesiredOutput, protected []ProtectedOutput, scopes []TargetOutputScope, prune bool) (TargetInspection, error) {
	if !filepath.IsAbs(statePath) {
		return TargetInspection{}, fmt.Errorf("state path must be absolute")
	}
	if _, err := os.Lstat(statePath); err == nil {
		return TargetInspection{}, fmt.Errorf("state directory appeared; inspect again")
	} else if !os.IsNotExist(err) {
		return TargetInspection{}, err
	}
	if err := pathcheck.MissingAncestor(statePath); err != nil {
		return TargetInspection{}, err
	}
	inspection, err := inspectExistingTargetsWithManifest(statePath, targetRoots, sourceRoots, desired, protected, scopes, prune, false, nil)
	if err != nil {
		return TargetInspection{}, err
	}
	if _, err := os.Lstat(statePath); err == nil {
		return TargetInspection{}, fmt.Errorf("state directory appeared; inspect again")
	} else if !os.IsNotExist(err) {
		return TargetInspection{}, err
	}
	if err := pathcheck.MissingAncestor(statePath); err != nil {
		return TargetInspection{}, err
	}
	inspection.Warnings = append(inspection.Warnings, "state directory is absent and was not created; ownership and pending recovery are not established")
	return inspection, nil
}

func loadInspectionManifest(stateRoot *os.Root) (*state.Manifest, error) {
	if _, err := stateRoot.Lstat("sync-pending.json"); !os.IsNotExist(err) {
		return nil, fmt.Errorf("interrupted sync requires inspection before planning")
	}
	journal, err := state.ReadJournal(stateRoot)
	if err != nil {
		return nil, err
	}
	if journal != nil {
		return nil, fmt.Errorf("pending journal requires recovery before planning")
	}
	return state.ReadManifest(stateRoot)
}

func inspectExistingTargetsWithManifest(statePath string, targetRoots []*os.Root, sourceRoots []string, desired []DesiredOutput, protected []ProtectedOutput, scopes []TargetOutputScope, prune, allowRetarget bool, manifest *state.Manifest) (TargetInspection, error) {
	if !filepath.IsAbs(statePath) || len(targetRoots) == 0 || len(sourceRoots) == 0 {
		return TargetInspection{}, fmt.Errorf("state, target and source roots are required")
	}
	destinationRoots := make([]string, 0, len(targetRoots))
	for _, root := range targetRoots {
		if root == nil {
			return TargetInspection{}, fmt.Errorf("target root is required")
		}
		destinationRoots = append(destinationRoots, root.Name())
	}
	if err := CheckOverlaps(sourceRoots, []string{statePath}); err != nil {
		return TargetInspection{}, fmt.Errorf("source and state paths overlap: %w", err)
	}
	checkRoots := append(append([]string{}, sourceRoots...), statePath)
	if err := CheckOverlaps(checkRoots, destinationRoots); err != nil {
		return TargetInspection{}, err
	}
	if err := validateOutputScopes(targetRoots, scopes); err != nil {
		return TargetInspection{}, err
	}
	var err error
	result := TargetInspection{Scope: "existing-target-roots-only", Capabilities: []TargetCapability{}, Skipped: []TargetSkipped{}, Directories: []DirectoryIntent{}, RecordMatches: []TargetPath{}, StaleRecords: []TargetPath{}, LastAppliedRoots: []state.SourceRoot{}, PruneRequested: prune, PruneEffective: prune, ManifestGeneration: "absent", Warnings: []string{"incomplete inspection: capabilities, source promotion, target-root creation, state-root ACL provenance, plan IDs and apply authorization are not established"}}
	protectedPaths := map[string]ProtectedOutput{}
	for _, item := range protected {
		if item.Artifact == "" || item.Name == "" || item.Reason == "" {
			return TargetInspection{}, fmt.Errorf("invalid protected output")
		}
		_, _, found, err := findTargetRoot(targetRoots, item.Destination)
		if err != nil {
			return TargetInspection{}, err
		}
		if !found {
			return TargetInspection{}, fmt.Errorf("protected output is outside target roots: %s", item.Destination)
		}
		scope := outputScope(item.Destination, "link", scopes)
		if item.Artifact != "skill" || scope == nil {
			return TargetInspection{}, fmt.Errorf("protected output is outside declared skill scopes: %s", item.Destination)
		}
		if item.Target != "" && scope.Target != "" && item.Target != scope.Target {
			return TargetInspection{}, fmt.Errorf("protected output target disagrees with scope")
		}
		if item.Target == "" {
			item.Target = scope.Target
		}
		key := targetPathKey(item.Destination)
		if _, exists := protectedPaths[key]; exists {
			return TargetInspection{}, fmt.Errorf("duplicate protected output: %s", item.Destination)
		}
		protectedPaths[key] = item
		result.Skipped = append(result.Skipped, TargetSkipped{Target: item.Target, Artifact: item.Artifact, Name: item.Name, Reason: item.Reason})
	}
	sort.Slice(result.Skipped, func(i, j int) bool {
		if result.Skipped[i].Target != result.Skipped[j].Target {
			return result.Skipped[i].Target < result.Skipped[j].Target
		}
		if result.Skipped[i].Artifact != result.Skipped[j].Artifact {
			return result.Skipped[i].Artifact < result.Skipped[j].Artifact
		}
		return result.Skipped[i].Name < result.Skipped[j].Name
	})
	desiredPaths := map[string]string{}
	for _, item := range desired {
		key := targetPathKey(item.Destination)
		if prior, exists := desiredPaths[key]; exists && prior != item.Destination {
			return TargetInspection{}, fmt.Errorf("ambiguous desired destination alias: %s", item.Destination)
		}
		desiredPaths[key] = item.Destination
	}
	owned := []state.OwnedEntry{}
	if manifest != nil {
		result.ManifestGeneration, result.LastAppliedSource = manifest.Generation, manifest.LastAppliedSource
		result.LastAppliedRoots = append(result.LastAppliedRoots, manifest.LastAppliedRoots...)
		for _, entry := range manifest.Entries {
			_, _, found, err := findTargetRoot(targetRoots, entry.Destination)
			if err != nil {
				return TargetInspection{}, err
			}
			if found {
				scope := outputScope(entry.Destination, entry.Kind, scopes)
				if scope == nil {
					result.Warnings = append(result.Warnings, "ownership record outside declared output scopes preserved without inspection: "+entry.Destination)
					continue
				}
				if item, skip := protectedPaths[targetPathKey(entry.Destination)]; skip {
					if item.Destination != entry.Destination {
						return TargetInspection{}, fmt.Errorf("ambiguous protected destination alias: %s", entry.Destination)
					}
					continue
				}
				if wanted, exists := desiredPaths[targetPathKey(entry.Destination)]; exists {
					if wanted != entry.Destination {
						return TargetInspection{}, fmt.Errorf("ambiguous owned destination alias: %s", entry.Destination)
					}
				} else if scope.SkipStale {
					result.Warnings = append(result.Warnings, "ownership record preserved; stale classification skipped for incomplete source: "+entry.Destination)
					continue
				}
				owned = append(owned, entry)
			}
		}
	}
	paths := map[string]bool{}
	requested := map[string]bool{}
	for _, item := range desired {
		if !matchesOutputScope(item.Destination, item.Kind, scopes) {
			return TargetInspection{}, fmt.Errorf("desired output outside declared scopes: %s", item.Destination)
		}
		if _, skip := protectedPaths[targetPathKey(item.Destination)]; skip {
			return TargetInspection{}, fmt.Errorf("destination is both desired and protected: %s", item.Destination)
		}
		_, _, found, err := findTargetRoot(targetRoots, item.Destination)
		if err != nil {
			return TargetInspection{}, err
		}
		if !found {
			return TargetInspection{}, fmt.Errorf("destination is outside target roots: %s", item.Destination)
		}
		paths[item.Destination] = false
		requested[item.Destination] = true
	}
	for _, entry := range owned {
		paths[entry.Destination] = entry.Kind == "copy"
	}
	observed := make(map[string]ObservedOutput, len(paths))
	missingDirectories := map[string]bool{}
	ordered := make([]string, 0, len(paths))
	for destination := range paths {
		ordered = append(ordered, destination)
	}
	sort.Strings(ordered)
	for _, destination := range ordered {
		copyExpected := paths[destination]
		targetRoot, relative, found, err := findTargetRoot(targetRoots, destination)
		if err != nil {
			return TargetInspection{}, err
		}
		if !found {
			return TargetInspection{}, fmt.Errorf("destination is outside target roots: %s", destination)
		}
		parents, err := MissingParents(targetRoot, filepath.ToSlash(relative))
		if err != nil {
			return TargetInspection{}, fmt.Errorf("cannot inspect parents of %s: %w", destination, err)
		}
		if len(parents) > 0 {
			observed[destination] = ObservedOutput{}
			if requested[destination] {
				for _, parent := range parents {
					missingDirectories[parent] = true
				}
			}
			continue
		}
		observation, err := observeScopedOutput(targetRoot, filepath.ToSlash(relative), copyExpected, scopes)
		if err != nil {
			return TargetInspection{}, fmt.Errorf("cannot inspect %s: %w", destination, err)
		}
		observed[destination] = observation
	}
	directories := make([]string, 0, len(missingDirectories))
	for directory := range missingDirectories {
		directories = append(directories, directory)
	}
	sort.Slice(directories, func(i, j int) bool {
		left := strings.Count(directories[i], string(filepath.Separator))
		right := strings.Count(directories[j], string(filepath.Separator))
		if left != right {
			return left < right
		}
		return directories[i] < directories[j]
	})
	for _, directory := range directories {
		result.Directories = append(result.Directories, DirectoryIntent{Target: targetForDirectory(directory, scopes), Destination: directory, Precondition: "absent"})
	}
	if warning := linkCapabilityWarning(runtime.GOOS, desired); warning != "" {
		result.Warnings = append(result.Warnings, warning)
	}
	result.Intents, err = BuildIntents(desired, owned, observed, prune, allowRetarget)
	if err != nil {
		return TargetInspection{}, err
	}
	for i := range result.Intents.Operations {
		result.Intents.Operations[i].Target = targetForDestination(result.Intents.Operations[i].Destination, scopes)
	}
	for i := range result.Intents.Conflicts {
		result.Intents.Conflicts[i].Target = targetForDestination(result.Intents.Conflicts[i].Destination, scopes)
	}
	for _, item := range result.Intents.Unchanged {
		result.RecordMatches = append(result.RecordMatches, TargetPath{Target: targetForDestination(item, scopes), Path: item})
	}
	for _, item := range result.Intents.Stale {
		result.StaleRecords = append(result.StaleRecords, TargetPath{Target: targetForDestination(item, scopes), Path: item})
	}
	sort.Strings(result.Warnings)
	result.Warnings = slices.Compact(result.Warnings)
	return result, nil
}
