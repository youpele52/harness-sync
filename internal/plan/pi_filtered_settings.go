package plan

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"harness-sync/internal/pi"
	"harness-sync/internal/securefs"
)

// A filtered view cannot prevent exposure through a separate pre-existing
// settings entry pointing at the full canonical directory. Never remove or
// adopt such entries during inspection.
func inspectPiExposure(root *os.Root, sourceSkills, filteredView string, portable []string, observed *PiSettingsInspection) (*IntentConflict, error) {
	if observed == nil {
		return nil, fmt.Errorf("Pi settings observation is required")
	}
	parent, err := securefs.OpenParentNoFollow(root, "settings.json")
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	current, err := parent.Observe()
	if err != nil {
		return nil, err
	}
	if current.Kind == "absent" {
		if observed.BeforeSHA256 != "" {
			return nil, fmt.Errorf("Pi settings changed while checking exposure")
		}
		observed.ConfiguredEntriesInspected = true
		return nil, nil
	}
	if current.Kind != "file" || current.Identity != observed.ObservedIdentity || current.ContentSHA256 != observed.BeforeSHA256 {
		return nil, fmt.Errorf("Pi settings changed while checking exposure")
	}
	data, err := parent.ReadRegular(1048576)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(data)
	if fmt.Sprintf("%x", digest) != current.ContentSHA256 {
		return nil, fmt.Errorf("Pi settings changed while checking exposure")
	}
	entries, err := pi.SkillEntries(data)
	if err != nil {
		return nil, err
	}
	for index, entry := range entries {
		if observed.Action == "replace" && observed.RequiresReviewedPlan && observed.OwnershipRecordMatches && observed.OwnedIndex != nil && *observed.OwnedIndex == index {
			continue
		}
		entryPath, known, err := piComparablePath(entry)
		if err != nil || !known {
			return &IntentConflict{Target: "pi", Destination: filepath.Join(root.Name(), "settings.json"), Reason: "existing Pi skill path equivalence is unverified; unverified or excluded skill exposure cannot be ruled out"}, nil
		}
		sourcePath, sourceKnown, err := piComparablePath(sourceSkills)
		if err != nil || !sourceKnown {
			return nil, fmt.Errorf("canonical Pi source skill path cannot be resolved")
		}
		entryKey, sourceKey := targetPathKey(entryPath), targetPathKey(sourcePath)
		if contains(entryKey, sourceKey) || contains(sourceKey, entryKey) {
			return &IntentConflict{Target: "pi", Destination: filepath.Join(root.Name(), "settings.json"), Reason: "existing Pi skill entry overlaps the source directory containing unverified or excluded skills; it is preserved and requires review"}, nil
		}
		shared, sharedKnown, sharedErr := piComparablePath(filepath.Dir(filepath.Dir(filteredView)))
		viewMatch, viewKnown, viewErr := equivalentPiSetting(entry, filteredView)
		if sharedErr != nil || !sharedKnown {
			return nil, fmt.Errorf("filtered Pi view path cannot be resolved")
		}
		if viewErr != nil || !viewKnown {
			return &IntentConflict{Target: "pi", Destination: filepath.Join(root.Name(), "settings.json"), Reason: "existing Pi skill path equivalence to the filtered view is unverified"}, nil
		}
		if (contains(targetPathKey(shared), entryKey) || contains(entryKey, targetPathKey(shared))) && !viewMatch {
			return &IntentConflict{Target: "pi", Destination: filepath.Join(root.Name(), "settings.json"), Reason: "existing Pi skill entry overlaps another filtered-view scope; it is preserved and requires review"}, nil
		}
		if len(portable) == 0 && viewMatch {
			return &IntentConflict{Target: "pi", Destination: filepath.Join(root.Name(), "settings.json"), Reason: "existing filtered-view entry requires ownership review when no portable skills remain"}, nil
		}
		if viewMatch {
			continue
		}
		discovery, discoveryConflict, err := inspectPiConfiguredDiscovery(entry, entryPath, sourceSkills, filteredView)
		if err != nil {
			return nil, fmt.Errorf("configured Pi skill path cannot be inspected: %w", err)
		}
		if discoveryConflict != nil {
			return discoveryConflict, nil
		}
		rechecked, known, err := piComparablePath(entry)
		if err != nil || !known || rechecked != entryPath {
			return nil, fmt.Errorf("configured Pi skill path changed while inspecting")
		}
		observed.ConfiguredDiscovery = append(observed.ConfiguredDiscovery, discovery)
	}
	final, err := parent.Observe()
	if err != nil || final.Kind != "file" || final.Identity != current.Identity || final.ContentSHA256 != current.ContentSHA256 {
		return nil, fmt.Errorf("Pi settings changed while checking configured discovery")
	}
	observed.ConfiguredEntriesInspected = true
	return nil, nil
}
