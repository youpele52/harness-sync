package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"

	"harness-sync/internal/state"
)

// Entry binds a path to a caller-produced inventory digest or destination
// precondition. Inventory may use one root-relative namespace or absolute
// paths; all other entries must be clean absolute paths. Values must include
// relevant identity, type and content; this package does not inspect files.
type Entry struct {
	Path  string `json:"path"`
	Value string `json:"value"`
}

// ApprovalInput contains the material that must be recomputed under lock.
// The caller must supply an observed primary root identity and revalidate it.
// It is not an authorization token and does not itself validate ownership.
type ApprovalInput struct {
	Source             string              `json:"source"`
	SourceRoot         string              `json:"source_root"`
	SourceRootIdentity string              `json:"source_root_identity"`
	SourceRoots        []Entry             `json:"additional_source_roots"`
	Destinations       []Entry             `json:"destinations"`
	Inventory          []Entry             `json:"inventory"`
	Preconditions      []Entry             `json:"preconditions"`
	Operations         []ApprovedOperation `json:"operations,omitempty"`
	StaleRecords       []state.OwnedEntry  `json:"stale_records,omitempty"`
	ManifestGeneration string              `json:"manifest_generation"`
	Prune              bool                `json:"prune"`
	SkipUnrequested    bool                `json:"skip_unrequested"`
	Bootstrap          bool                `json:"bootstrap"`
	PreparePiAgents    bool                `json:"prepare_pi_agents"`
	PiCapability       PiCapability        `json:"pi_capability"`
	PiSkillView        *PiSkillView        `json:"pi_skill_view,omitempty"`
	WindowsSkillModes  []WindowsSkillMode  `json:"windows_skill_modes,omitempty"`
}

// ApprovalID hashes canonicalized inputs without changing caller-owned slices.
// Duplicate or incomplete paths are rejected rather than ambiguously encoded.
func ApprovalID(input ApprovalInput) (string, error) {
	if input.Source == "" || input.SourceRoot == "" || !usableRootIdentity(input.SourceRootIdentity, false) || input.ManifestGeneration == "" {
		return "", fmt.Errorf("source, root, root identity and manifest generation are required")
	}
	if input.Prune && input.SkipUnrequested {
		return "", fmt.Errorf("prune cannot be combined with unverified source promotion")
	}
	if !filepath.IsAbs(input.SourceRoot) || filepath.Clean(input.SourceRoot) != input.SourceRoot {
		return "", fmt.Errorf("source root must be clean and absolute")
	}
	var err error
	if input.PiSkillView, err = canonicalPiSkillView(input.PiSkillView); err != nil {
		return "", err
	}
	if input.SourceRoots, err = canonicalPathEntries(input.SourceRoots); err != nil {
		return "", err
	}
	for _, root := range input.SourceRoots {
		if !usableRootIdentity(root.Value, true) {
			return "", fmt.Errorf("source root identity is unverified")
		}
	}
	if input.Destinations, err = canonicalPathEntries(input.Destinations); err != nil {
		return "", err
	}
	if input.Inventory, err = canonicalInventoryEntries(input.Inventory); err != nil {
		return "", err
	}
	if input.Preconditions, err = canonicalPathEntries(input.Preconditions); err != nil {
		return "", err
	}
	if input.Operations, err = canonicalApprovedOperations(input.Operations, input.Destinations); err != nil {
		return "", err
	}
	if input.StaleRecords, err = canonicalStaleRecords(input.StaleRecords, input); err != nil {
		return "", err
	}
	for _, operation := range input.Operations {
		if operation.Action == "delete" && !input.Prune {
			return "", fmt.Errorf("delete requires reviewed prune intent")
		}
	}
	if input.WindowsSkillModes, err = canonicalWindowsModes(input.WindowsSkillModes, input.Destinations); err != nil {
		return "", err
	}
	if input.PiSkillView != nil {
		covered := contains(input.SourceRoot, input.PiSkillView.SourcePath)
		for _, root := range input.SourceRoots {
			if contains(root.Path, input.PiSkillView.SourcePath) {
				covered = true
			}
		}
		if !covered || len(input.Inventory) == 0 {
			return "", fmt.Errorf("Pi skill source must be covered by a fingerprinted source inventory")
		}
		roots := []string{input.SourceRoot}
		for _, root := range input.SourceRoots {
			roots = append(roots, root.Path)
		}
		for _, root := range roots {
			if contains(targetPathKey(root), targetPathKey(input.PiSkillView.TargetRoot)) || contains(targetPathKey(input.PiSkillView.TargetRoot), targetPathKey(root)) {
				return "", fmt.Errorf("Pi target overlaps a source root")
			}
			if input.PiSkillView.Mode == "filtered" && (contains(targetPathKey(root), targetPathKey(input.PiSkillView.StateRoot)) || contains(targetPathKey(input.PiSkillView.StateRoot), targetPathKey(root))) {
				return "", fmt.Errorf("Pi state root overlaps a source root")
			}
		}
	}
	payload, err := json.Marshal(struct {
		Version int           `json:"version"`
		Input   ApprovalInput `json:"input"`
	}{15, input})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(payload)
	return hex.EncodeToString(sum[:]), nil
}

func usableRootIdentity(value string, allowAbsent bool) bool {
	if value == "" || strings.TrimSpace(value) != value {
		return false
	}
	switch strings.ToLower(value) {
	case "unknown", "unverified", "not_checked":
		return false
	case "absent":
		return allowAbsent && value == "absent"
	default:
		return true
	}
}

func canonicalPathEntries(entries []Entry) ([]Entry, error) {
	seen := map[string]bool{}
	for _, entry := range entries {
		if !filepath.IsAbs(entry.Path) || filepath.Clean(entry.Path) != entry.Path {
			return nil, fmt.Errorf("plan path must be clean and absolute")
		}
		key := targetPathKey(entry.Path)
		if seen[key] {
			return nil, fmt.Errorf("duplicate or case-ambiguous plan path")
		}
		seen[key] = true
	}
	return canonicalEntries(entries)
}

func canonicalInventoryEntries(entries []Entry) ([]Entry, error) {
	mode := ""
	seen := map[string]bool{}
	for _, entry := range entries {
		kind := "relative"
		if filepath.IsAbs(entry.Path) {
			kind = "absolute"
			if filepath.Clean(entry.Path) != entry.Path {
				return nil, fmt.Errorf("inventory path must be clean")
			}
		} else if !fs.ValidPath(entry.Path) || strings.Contains(entry.Path, `\`) {
			return nil, fmt.Errorf("relative inventory path is invalid")
		}
		if mode != "" && mode != kind {
			return nil, fmt.Errorf("cannot mix absolute and relative inventory paths")
		}
		mode = kind
		key := targetPathKey(entry.Path)
		if seen[key] {
			return nil, fmt.Errorf("duplicate or case-ambiguous inventory path")
		}
		seen[key] = true
	}
	return canonicalEntries(entries)
}

func canonicalEntries(entries []Entry) ([]Entry, error) {
	result := append([]Entry{}, entries...)
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	for i, entry := range result {
		if entry.Path == "" || entry.Value == "" {
			return nil, fmt.Errorf("empty plan entry")
		}
		if i > 0 && result[i-1].Path == entry.Path {
			return nil, fmt.Errorf("duplicate plan entry: %s", entry.Path)
		}
	}
	return result, nil
}
