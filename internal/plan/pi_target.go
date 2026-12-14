package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"harness-sync/internal/state"
)

type PiTargetInput struct {
	StatePath          string
	StateRoot          *os.Root
	PiRoot             *os.Root
	SourceRoot         string
	SourceRoots        []string
	SourceSkills       string
	SkipUnrequested    bool
	ForceFiltered      bool
	PortableSkills     []string
	ExcludedSkills     []string
	SourceAgents       []string
	PreparedAgents     []AgentCandidate
	PrepareAgents      bool
	VerifiedCapability *VerifiedPiCapability
	OtherRoots         []*os.Root
	OtherDesired       []DesiredOutput
	OtherProtected     []ProtectedOutput
	OtherScopes        []TargetOutputScope
	Prune              bool
}

// InspectPiTarget is a read-only, non-authorizing preview. When exclusions
// exist, it proposes an independently owned filtered view rather than exposing
// the canonical directory. Unverified agents are skipped by default.
func InspectPiTarget(input PiTargetInput) (TargetInspection, error) {
	if input.Prune && input.SkipUnrequested {
		return TargetInspection{}, fmt.Errorf("prune unavailable while source definitions are skipped or unverified")
	}
	if input.PiRoot == nil || !filepath.IsAbs(input.StatePath) || !filepath.IsAbs(input.SourceRoot) {
		return TargetInspection{}, fmt.Errorf("absolute source, state and existing Pi roots are required")
	}
	sourceRoots := append([]string{input.SourceRoot}, input.SourceRoots...)
	for _, root := range sourceRoots {
		if !filepath.IsAbs(root) || filepath.Clean(root) != root {
			return TargetInspection{}, fmt.Errorf("source roots must be clean and absolute")
		}
	}
	sourceSkills := input.SourceSkills
	if sourceSkills == "" {
		sourceSkills = filepath.Join(input.SourceRoot, "skills")
	}
	if !filepath.IsAbs(sourceSkills) || filepath.Clean(sourceSkills) != sourceSkills {
		return TargetInspection{}, fmt.Errorf("source skill root must be clean and absolute")
	}
	covered := false
	for _, root := range sourceRoots {
		if contains(root, sourceSkills) {
			covered = true
		}
	}
	if !covered {
		return TargetInspection{}, fmt.Errorf("source skill root is outside declared source roots")
	}
	if len(input.ExcludedSkills) != 0 || input.ForceFiltered {
		if err := CheckOverlaps(sourceRoots, []string{input.StatePath}); err != nil {
			return TargetInspection{}, err
		}
	}
	if input.StateRoot != nil && filepath.Clean(input.StateRoot.Name()) != filepath.Clean(input.StatePath) {
		return TargetInspection{}, fmt.Errorf("state root does not match selected path")
	}
	roots := append([]*os.Root{input.PiRoot}, input.OtherRoots...)
	rootPaths := make([]string, 0, len(roots))
	for _, root := range roots {
		if root == nil {
			return TargetInspection{}, fmt.Errorf("target root is required")
		}
		rootPaths = append(rootPaths, root.Name())
	}
	if err := CheckOverlaps(append(append([]string{}, sourceRoots...), input.StatePath), rootPaths); err != nil {
		return TargetInspection{}, err
	}
	var manifest *state.Manifest
	var err error
	if input.StateRoot != nil {
		manifest, err = loadInspectionManifest(input.StateRoot)
		if err != nil {
			return TargetInspection{}, err
		}
	} else {
		if _, err := os.Lstat(input.StatePath); err == nil {
			return TargetInspection{}, fmt.Errorf("state directory appeared; inspect again")
		} else if !os.IsNotExist(err) {
			return TargetInspection{}, err
		}
	}
	portable := append([]string{}, input.PortableSkills...)
	sort.Strings(portable)
	for i, name := range portable {
		if !portableName.MatchString(name) || (i > 0 && portable[i-1] == name) {
			return TargetInspection{}, fmt.Errorf("invalid or duplicate portable Pi skill")
		}
	}
	settingsSkills := sourceSkills
	var filteredView *PiFilteredViewInspection
	if len(input.ExcludedSkills) != 0 || input.ForceFiltered {
		view, err := inspectPiFilteredView(input.StatePath, input.PiRoot.Name(), input.StateRoot, manifest, sourceSkills, portable, input.ExcludedSkills, input.Prune, input.SkipUnrequested)
		if err != nil {
			return TargetInspection{}, err
		}
		switch {
		case input.ForceFiltered && len(input.ExcludedSkills) > 0:
			view.Reason = "excluded and uninspected source skill entries"
		case input.ForceFiltered:
			view.Reason = "uninspected source skill entries"
		default:
			view.Reason = "portability-excluded source skills"
		}
		filteredView = &view
		settingsSkills = view.Path
	}
	settings, evidence, settingsConflict, err := inspectPiSettings(input.PiRoot, manifest, settingsSkills, portable)
	if err != nil {
		return TargetInspection{}, err
	}
	var exposureConflict, sharedRootConflict *IntentConflict
	if filteredView != nil {
		filteredView.SharedDiscovery, sharedRootConflict = piSharedRootExposure(sourceSkills, input.PiRoot.Name(), settingsSkills)
		exposureConflict, err = inspectPiExposure(input.PiRoot, sourceSkills, settingsSkills, portable, &settings)
		if err != nil {
			return TargetInspection{}, err
		}
	}
	capability := PiCapability{Status: evidence.Status, ExtensionVersion: evidence.Version, CheckedScope: evidence.CheckedScope, Evidence: evidence.Message}
	if input.VerifiedCapability != nil {
		capability = input.VerifiedCapability.capability
		if capability.Status != "verified" {
			return TargetInspection{}, fmt.Errorf("invalid verified Pi capability evidence")
		}
	}
	agentsActive := capability.Status == "verified" || input.PrepareAgents
	agentPreview, err := PreviewPiAgents(capability, input.PrepareAgents, filepath.Join(input.PiRoot.Name(), "agents"), input.SourceAgents)
	if err != nil {
		return TargetInspection{}, err
	}
	if !agentsActive && len(input.PreparedAgents) != 0 {
		return TargetInspection{}, fmt.Errorf("unverified Pi agents require explicit preparation")
	}
	if agentsActive {
		expected := append([]string{}, input.SourceAgents...)
		actual := make([]string, 0, len(input.PreparedAgents))
		for _, agent := range input.PreparedAgents {
			actual = append(actual, agent.Name)
		}
		sort.Strings(expected)
		sort.Strings(actual)
		if !slices.Equal(expected, actual) {
			return TargetInspection{}, fmt.Errorf("prepared Pi agent inventory is incomplete")
		}
	}
	files, err := AgentFileIntents(filepath.Join(input.PiRoot.Name(), "agents"), ".md", input.PreparedAgents)
	if err != nil {
		return TargetInspection{}, err
	}
	desired := append([]DesiredOutput{}, input.OtherDesired...)
	for _, file := range files {
		desired = append(desired, file.Desired)
	}
	// Settings is handled separately and cannot be interpreted as a stale file.
	filtered := withoutPiSettings(manifest, settings.Path)
	if filteredView != nil {
		filtered = withoutPiView(filtered, filteredView.Path)
	}
	scopes := append([]TargetOutputScope{}, input.OtherScopes...)
	scopes = append(scopes, TargetOutputScope{Target: "pi", Root: filepath.Join(input.PiRoot.Name(), "agents"), Artifact: "agent", Suffix: ".md", SkipStale: !agentsActive || input.SkipUnrequested})
	var result TargetInspection
	if input.StateRoot == nil {
		result, err = InspectExistingTargetsWithoutState(input.StatePath, roots, sourceRoots, desired, input.OtherProtected, scopes, input.Prune)
	} else {
		result, err = inspectExistingTargetsWithManifest(input.StatePath, roots, sourceRoots, desired, input.OtherProtected, scopes, input.Prune, false, filtered)
	}
	if err != nil {
		return TargetInspection{}, err
	}
	result.Target, result.PiAgents, result.PiSettings, result.PortableSkills = "pi", &agentPreview, &settings, portable
	if filteredView != nil {
		result.PiFilteredView = filteredView
		if runtime.GOOS == "windows" && len(portable) > 0 {
			result.Warnings = append(result.Warnings, "Windows Pi view symlink capability is unverified; restricted-user copy fallback is not implemented or authorized")
		}
		result.Directories = append(result.Directories, filteredView.Directories...)
		result.Intents.Operations = append(result.Intents.Operations, filteredView.Intents.Operations...)
		result.Intents.Unchanged = append(result.Intents.Unchanged, filteredView.Intents.Unchanged...)
		result.Intents.Stale = append(result.Intents.Stale, filteredView.Intents.Stale...)
		result.Intents.Conflicts = append(result.Intents.Conflicts, filteredView.Intents.Conflicts...)
		for _, item := range filteredView.Intents.Unchanged {
			result.RecordMatches = append(result.RecordMatches, TargetPath{Target: "pi", Path: item})
		}
		for _, item := range filteredView.Intents.Stale {
			result.StaleRecords = append(result.StaleRecords, TargetPath{Target: "pi", Path: item})
		}
		result.Intents.Blocked = result.Intents.Blocked || filteredView.Intents.Blocked
		result.Intents.RequiresReviewedPlan = result.Intents.RequiresReviewedPlan || filteredView.Intents.RequiresReviewedPlan
		result.Warnings = append(result.Warnings, filteredView.Warning)
	}
	result.Capabilities = []TargetCapability{
		{Artifact: "skills", Status: "not_checked", Scope: "user", Evidence: "Pi native skill recognition has not been checked"},
		{Artifact: "agents", Status: "not_checked", Scope: evidence.Scope(), Evidence: evidence.Message},
	}
	if capability.Status == "verified" {
		result.Capabilities[1] = TargetCapability{Artifact: "agents", Status: "verified", Scope: capability.CheckedScope, Evidence: capability.Evidence}
	}
	if !agentsActive {
		for _, name := range input.SourceAgents {
			result.Skipped = append(result.Skipped, TargetSkipped{Target: "pi", Artifact: "agent", Name: name, Reason: agentPreview.Reason})
		}
		result.Warnings = append(result.Warnings, "unverified Pi agent definitions and their ownership records are preserved without prune")
	}
	if settings.Action == "stale" {
		result.StaleRecords = append(result.StaleRecords, TargetPath{Target: "pi", Path: settings.Path})
		result.Intents.Stale = append(result.Intents.Stale, settings.Path)
		sort.Strings(result.Intents.Stale)
	}
	if settingsConflict != nil {
		settingsConflict.Target = "pi"
		result.Intents.Conflicts = append(result.Intents.Conflicts, *settingsConflict)
		result.Intents.Blocked = true
	}
	if exposureConflict != nil {
		result.Intents.Conflicts = append(result.Intents.Conflicts, *exposureConflict)
		result.Intents.Blocked = true
	}
	if sharedRootConflict != nil {
		result.Intents.Conflicts = append(result.Intents.Conflicts, *sharedRootConflict)
		result.Intents.Blocked = true
	}
	if settings.RequiresReviewedPlan {
		result.Intents.RequiresReviewedPlan = true
		for i := range result.Intents.Operations {
			result.Intents.Operations[i].RequiresReviewedPlan = true
		}
		if result.PiFilteredView != nil {
			result.PiFilteredView.Intents.RequiresReviewedPlan = true
			for i := range result.PiFilteredView.Intents.Operations {
				result.PiFilteredView.Intents.Operations[i].RequiresReviewedPlan = true
			}
		}
	}
	sort.Slice(result.Directories, func(i, j int) bool {
		a, b := result.Directories[i].Destination, result.Directories[j].Destination
		da, db := strings.Count(a, string(filepath.Separator)), strings.Count(b, string(filepath.Separator))
		if da != db {
			return da < db
		}
		return a < b
	})
	sort.Slice(result.Intents.Operations, func(i, j int) bool {
		return result.Intents.Operations[i].Destination < result.Intents.Operations[j].Destination
	})
	sort.Strings(result.Intents.Unchanged)
	sort.Strings(result.Intents.Stale)
	sort.Slice(result.Intents.Conflicts, func(i, j int) bool {
		a, b := result.Intents.Conflicts[i], result.Intents.Conflicts[j]
		if a.Destination != b.Destination {
			return a.Destination < b.Destination
		}
		return a.Reason < b.Reason
	})
	if capability.Status != "verified" {
		result.Warnings = append(result.Warnings, "Pi extension loading and delegation are not verified")
	}
	result.Warnings = append(result.Warnings, "Pi skill recognition and source promotion are not verified", "Pi settings backup, journal and apply authorization are not established")
	return result, nil
}

func withoutPiView(manifest *state.Manifest, view string) *state.Manifest {
	if manifest == nil {
		return nil
	}
	copyManifest := *manifest
	copyManifest.Entries = make([]state.OwnedEntry, 0, len(manifest.Entries))
	parent := filepath.Dir(view)
	shared := filepath.Dir(parent)
	for _, entry := range manifest.Entries {
		key := targetPathKey(entry.Destination)
		if key == targetPathKey(shared) || key == targetPathKey(parent) || contains(targetPathKey(view), key) {
			continue
		}
		copyManifest.Entries = append(copyManifest.Entries, entry)
	}
	return &copyManifest
}

func withoutPiSettings(manifest *state.Manifest, settingsPath string) *state.Manifest {
	if manifest == nil {
		return nil
	}
	copyManifest := *manifest
	copyManifest.Entries = make([]state.OwnedEntry, 0, len(manifest.Entries))
	for _, entry := range manifest.Entries {
		if entry.Destination != settingsPath {
			copyManifest.Entries = append(copyManifest.Entries, entry)
		}
	}
	return &copyManifest
}
