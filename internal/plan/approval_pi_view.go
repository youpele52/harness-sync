package plan

import (
	"encoding/hex"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

type PiSourceIssue struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

type PiExcludedSkill struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// PiSkillView binds the reviewed path, membership and exclusion reasons. It is
// input to a fingerprint, not proof of ownership or native Pi recognition.
type PiSkillView struct {
	Mode                       string                  `json:"mode"`
	Path                       string                  `json:"path"`
	SourcePath                 string                  `json:"source_path"`
	TargetRoot                 string                  `json:"target_root"`
	TargetRootIdentity         string                  `json:"target_root_identity"`
	StateRoot                  string                  `json:"state_root"`
	StateRootIdentity          string                  `json:"state_root_identity"`
	SharedSkillRoot            string                  `json:"shared_skill_root"`
	SharedRootResolved         string                  `json:"shared_root_resolved"`
	SharedRootIdentity         string                  `json:"shared_root_identity"`
	SharedRootSnapshot         string                  `json:"shared_root_snapshot"`
	SettingsPath               string                  `json:"settings_path"`
	SettingsIdentity           string                  `json:"settings_identity,omitempty"`
	SettingsBefore             string                  `json:"settings_before"`
	SettingsAfter              string                  `json:"settings_after"`
	OwnedIndex                 *int                    `json:"owned_index,omitempty"`
	OwnedValue                 string                  `json:"owned_value,omitempty"`
	Portable                   []string                `json:"portable"`
	Excluded                   []PiExcludedSkill       `json:"excluded"`
	Uninspected                []PiSourceIssue         `json:"uninspected"`
	ConfiguredDiscovery        []PiConfiguredDiscovery `json:"configured_discovery"`
	ConfiguredEntriesInspected bool                    `json:"configured_entries_inspected"`
}

func validApprovalHash(value string) bool {
	if len(value) != 64 || value != strings.ToLower(value) {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func canonicalPiSkillView(input *PiSkillView) (*PiSkillView, error) {
	if input == nil {
		return nil, nil
	}
	result := *input
	if !result.ConfiguredEntriesInspected {
		return nil, fmt.Errorf("Pi configured settings entries have not been inspected")
	}
	if result.Mode != "canonical" && result.Mode != "filtered" {
		return nil, fmt.Errorf("invalid Pi skill view mode")
	}
	for _, path := range []string{result.Path, result.SourcePath, result.TargetRoot, result.StateRoot, result.SharedSkillRoot, result.SharedRootResolved} {
		if !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return nil, fmt.Errorf("Pi view, source, target, and state paths must be clean and absolute")
		}
	}
	if !usableRootIdentity(result.TargetRootIdentity, false) || !usableRootIdentity(result.StateRootIdentity, true) || !usableRootIdentity(result.SharedRootIdentity, true) {
		return nil, fmt.Errorf("Pi target, state, and shared discovery root preconditions are required")
	}
	if result.SharedRootIdentity == "absent" {
		if result.SharedRootSnapshot != "absent" {
			return nil, fmt.Errorf("absent Pi shared root requires an absent snapshot")
		}
	} else if !validApprovalHash(result.SharedRootSnapshot) {
		return nil, fmt.Errorf("Pi shared discovery snapshot is invalid")
	}
	if result.SettingsPath != filepath.Join(result.TargetRoot, "settings.json") {
		return nil, fmt.Errorf("Pi settings path does not match the target root")
	}
	if result.SettingsBefore == "absent" {
		if result.SettingsIdentity != "" || result.OwnedIndex != nil || result.OwnedValue != "" {
			return nil, fmt.Errorf("absent Pi settings cannot have prior ownership")
		}
	} else if !validApprovalHash(result.SettingsBefore) || result.SettingsIdentity == "" {
		return nil, fmt.Errorf("Pi settings precondition lacks identity or hash")
	}
	if result.SettingsAfter == "absent" {
		if result.SettingsBefore != "absent" {
			return nil, fmt.Errorf("removing Pi settings is not supported")
		}
	} else if !validApprovalHash(result.SettingsAfter) {
		return nil, fmt.Errorf("Pi settings result hash is invalid")
	}
	if result.OwnedIndex != nil {
		if *result.OwnedIndex < 0 || result.OwnedValue == "" {
			return nil, fmt.Errorf("invalid owned Pi settings entry")
		}
		index := *result.OwnedIndex
		result.OwnedIndex = &index
	} else if result.OwnedValue != "" {
		return nil, fmt.Errorf("Pi settings entry value lacks an index")
	}
	if result.Mode == "filtered" && result.Path != PiFilteredViewPath(result.StateRoot, result.TargetRoot) {
		return nil, fmt.Errorf("filtered Pi view does not match its target and state roots")
	}
	for _, other := range []string{result.SourcePath, result.StateRoot} {
		if contains(targetPathKey(result.TargetRoot), targetPathKey(other)) || contains(targetPathKey(other), targetPathKey(result.TargetRoot)) {
			return nil, fmt.Errorf("Pi target overlaps source or state root")
		}
	}
	if result.Mode == "filtered" && (contains(targetPathKey(result.StateRoot), targetPathKey(result.SourcePath)) || contains(targetPathKey(result.SourcePath), targetPathKey(result.StateRoot))) {
		return nil, fmt.Errorf("Pi state root overlaps source skills")
	}
	if result.Mode == "canonical" && result.Path != result.SourcePath {
		return nil, fmt.Errorf("canonical Pi view must use the source skill path")
	}
	if result.Mode == "filtered" && (contains(targetPathKey(result.SharedRootResolved), targetPathKey(result.SourcePath)) || contains(targetPathKey(result.SourcePath), targetPathKey(result.SharedRootResolved))) {
		return nil, fmt.Errorf("Pi shared discovery root overlaps filtered source skills")
	}
	if result.Mode == "filtered" && (contains(targetPathKey(result.Path), targetPathKey(result.SourcePath)) || contains(targetPathKey(result.SourcePath), targetPathKey(result.Path))) {
		return nil, fmt.Errorf("filtered Pi view overlaps the source skill path")
	}
	if len(result.Portable) > 0 && result.SettingsAfter == "absent" {
		return nil, fmt.Errorf("portable Pi skills require a settings result")
	}
	result.Portable = append([]string{}, input.Portable...)
	result.Excluded = append([]PiExcludedSkill{}, input.Excluded...)
	result.Uninspected = append([]PiSourceIssue{}, input.Uninspected...)
	result.ConfiguredDiscovery = append([]PiConfiguredDiscovery{}, input.ConfiguredDiscovery...)
	sort.Strings(result.Portable)
	sort.Slice(result.Excluded, func(i, j int) bool { return result.Excluded[i].Name < result.Excluded[j].Name })
	sort.Slice(result.Uninspected, func(i, j int) bool { return result.Uninspected[i].Path < result.Uninspected[j].Path })
	sort.Slice(result.ConfiguredDiscovery, func(i, j int) bool {
		a, b := result.ConfiguredDiscovery[i], result.ConfiguredDiscovery[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.ResolvedPath < b.ResolvedPath
	})
	seen := map[string]bool{}
	for _, name := range result.Portable {
		if !portableName.MatchString(name) || seen[name] {
			return nil, fmt.Errorf("invalid or duplicate Pi portable skill")
		}
		seen[name] = true
	}
	for _, item := range result.Excluded {
		if !portableName.MatchString(item.Name) || strings.TrimSpace(item.Reason) == "" || seen[item.Name] {
			return nil, fmt.Errorf("invalid or duplicate Pi excluded skill")
		}
		seen[item.Name] = true
	}
	issueKeys := map[string]bool{}
	for _, issue := range result.Uninspected {
		if !fs.ValidPath(issue.Path) || !strings.HasPrefix(issue.Path, "skills/") || strings.Contains(issue.Path, `\`) || strings.TrimSpace(issue.Reason) == "" {
			return nil, fmt.Errorf("invalid uninspected Pi source issue")
		}
		key := targetPathKey(issue.Path)
		if issueKeys[key] {
			return nil, fmt.Errorf("duplicate or case-ambiguous uninspected Pi source issue")
		}
		issueKeys[key] = true
		parts := strings.Split(issue.Path, "/")
		if len(parts) > 1 && seen[targetPathKey(parts[1])] {
			return nil, fmt.Errorf("Pi source skill is both classified and uninspected")
		}
	}
	for i, item := range result.ConfiguredDiscovery {
		if item.Path == "" || !filepath.IsAbs(item.ResolvedPath) || filepath.Clean(item.ResolvedPath) != item.ResolvedPath || strings.TrimSpace(item.Evidence) == "" {
			return nil, fmt.Errorf("invalid configured Pi discovery evidence")
		}
		switch item.Status {
		case "absent":
			if item.Identity != "absent" || item.SnapshotSHA256 != "absent" {
				return nil, fmt.Errorf("invalid absent Pi discovery evidence")
			}
		case "file", "directory":
			if !usableRootIdentity(item.Identity, false) || !validApprovalHash(item.SnapshotSHA256) {
				return nil, fmt.Errorf("unverified configured Pi discovery evidence")
			}
		default:
			return nil, fmt.Errorf("configured Pi discovery status is unverified")
		}
		if result.Mode == "filtered" && (contains(targetPathKey(item.ResolvedPath), targetPathKey(result.SourcePath)) || contains(targetPathKey(result.SourcePath), targetPathKey(item.ResolvedPath))) {
			return nil, fmt.Errorf("configured Pi discovery overlaps filtered source skills")
		}
		if i > 0 && result.ConfiguredDiscovery[i-1].Path == item.Path && result.ConfiguredDiscovery[i-1] != item {
			return nil, fmt.Errorf("configured Pi discovery observations disagree")
		}
	}
	if result.Mode == "canonical" && (len(result.Excluded) != 0 || len(result.Uninspected) != 0) {
		return nil, fmt.Errorf("canonical Pi view cannot expose excluded or uninspected skills")
	}
	return &result, nil
}
