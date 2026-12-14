package plan

import (
	"fmt"
	"path/filepath"

	"harness-sync/internal/state"
)

// piSettingsOwner returns only an exact settings-entry record. Alias matches
// are conflicts, never migration or ownership proof.
func piSettingsOwner(manifest *state.Manifest, settingsPath string) (*state.OwnedEntry, error) {
	if manifest == nil {
		return nil, nil
	}
	settingsParent, err := ResolvePath(filepath.Dir(settingsPath))
	if err != nil {
		return nil, err
	}
	settingsKey := targetPathKey(filepath.Join(settingsParent, filepath.Base(settingsPath)))
	var owner *state.OwnedEntry
	for i := range manifest.Entries {
		entry := &manifest.Entries[i]
		parent, err := ResolvePath(filepath.Dir(entry.Destination))
		if err != nil {
			return nil, err
		}
		key := targetPathKey(filepath.Join(parent, filepath.Base(entry.Destination)))
		if key != settingsKey {
			continue
		}
		if entry.Destination != settingsPath {
			return nil, fmt.Errorf("ambiguous Pi settings ownership alias")
		}
		if entry.Kind != "settings-entry" {
			return nil, fmt.Errorf("Pi settings path has an incompatible ownership record")
		}
		if owner != nil {
			return nil, fmt.Errorf("duplicate Pi settings ownership")
		}
		owner = entry
	}
	return owner, nil
}
