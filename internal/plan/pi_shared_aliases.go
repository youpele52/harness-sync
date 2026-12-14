package plan

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"

	"harness-sync/internal/securefs"
)

type piSharedEntry struct {
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	Identity   string `json:"identity"`
	HardLinks  uint64 `json:"hard_links"`
	Hash       string `json:"hash"`
	LinkTarget string `json:"link_target"`
}

// inspectPiSharedAliases observes direct discovery entries and each direct
// directory's SKILL.md without following links. Other native discovery forms
// remain explicitly unverified and cannot authorize a write.
func inspectPiSharedAliases(root *os.Root, sourceSkills, filteredView string) (string, *IntentConflict, error) {
	directory, err := root.Open(".")
	if err != nil {
		return "", nil, err
	}
	defer directory.Close()
	before, err := directory.Stat()
	if err != nil {
		return "", nil, err
	}
	children, err := directory.ReadDir(10001)
	if err != nil && err != io.EOF {
		return "", nil, err
	}
	if len(children) > 10000 {
		return "", nil, fmt.Errorf("Pi discovery directory exceeds entry limit")
	}
	sort.Slice(children, func(i, j int) bool { return children[i].Name() < children[j].Name() })
	entries := []piSharedEntry{}
	for _, child := range children {
		relative := child.Name()
		observation, err := observePiSharedEntry(root, relative)
		if err != nil {
			return "", nil, err
		}
		if observation.Kind == "absent" {
			return "", nil, fmt.Errorf("shared skill entry disappeared while inspecting")
		}
		entries = append(entries, piSharedEntry{Path: relative, Kind: observation.Kind, Identity: observation.Identity, HardLinks: observation.HardLinkCount, Hash: observation.ContentSHA256, LinkTarget: observation.LinkTarget})
		if conflict := piSharedAliasConflict(root, relative, sourceSkills, filteredView, observation); conflict != nil {
			return "", conflict, nil
		}
		if observation.Kind != "directory" {
			continue
		}
		skill := path.Join(relative, "SKILL.md")
		definition, err := observePiSharedEntry(root, skill)
		if err != nil {
			return "", nil, err
		}
		if definition.Kind == "directory" {
			return "", &IntentConflict{Target: "pi", Destination: filepath.Join(root.Name(), filepath.FromSlash(skill)), Reason: "shared Pi skill definition is not a regular file"}, nil
		}
		entries = append(entries, piSharedEntry{Path: skill, Kind: definition.Kind, Identity: definition.Identity, HardLinks: definition.HardLinkCount, Hash: definition.ContentSHA256, LinkTarget: definition.LinkTarget})
		if conflict := piSharedAliasConflict(root, skill, sourceSkills, filteredView, definition); conflict != nil {
			return "", conflict, nil
		}
	}
	after, err := directory.Stat()
	if err != nil || !sameSnapshotInfo(before, after) {
		return "", nil, fmt.Errorf("shared skill directory changed while inspecting")
	}
	data, err := json.Marshal(entries)
	if err != nil {
		return "", nil, err
	}
	digest := sha256.Sum256(data)
	return fmt.Sprintf("%x", digest), nil, nil
}

func observePiSharedEntry(root *os.Root, relative string) (securefs.Observation, error) {
	info, err := root.Lstat(relative)
	if err == nil && info.Mode().IsRegular() && info.Size() > 4194304 {
		return securefs.Observation{}, fmt.Errorf("shared Pi skill entry exceeds inspection limit: %s", relative)
	}
	if err != nil && !os.IsNotExist(err) {
		return securefs.Observation{}, err
	}
	parent, err := securefs.OpenParentNoFollow(root, relative)
	if err != nil {
		return securefs.Observation{}, err
	}
	defer parent.Close()
	return parent.ObserveBounded(4194304)
}

func piSharedAliasConflict(root *os.Root, relative, sourceSkills, filteredView string, observed securefs.Observation) *IntentConflict {
	destination := filepath.Join(root.Name(), filepath.FromSlash(relative))
	if observed.Kind == "reparse" || observed.Kind == "other" {
		return &IntentConflict{Target: "pi", Destination: destination, Reason: "shared Pi discovery object type or reparse target is unverified"}
	}
	if observed.Kind == "file" && observed.HardLinkCount != 1 {
		return &IntentConflict{Target: "pi", Destination: destination, Reason: "shared Pi discovery file has an unverified hard-link count"}
	}
	if observed.Kind != "link" {
		return nil
	}
	target := absoluteObservedTarget(destination, observed.LinkTarget)
	if target == "" {
		return &IntentConflict{Target: "pi", Destination: destination, Reason: "shared Pi discovery alias has no resolvable target"}
	}
	if err := CheckOverlap(sourceSkills, []string{target}); err != nil {
		return &IntentConflict{Target: "pi", Destination: destination, Reason: "shared Pi discovery alias may expose excluded or uninspected source skills: " + err.Error()}
	}
	if err := CheckOverlap(filteredView, []string{target}); err != nil {
		return &IntentConflict{Target: "pi", Destination: destination, Reason: "shared Pi discovery alias may duplicate the filtered view: " + err.Error()}
	}
	return nil
}
