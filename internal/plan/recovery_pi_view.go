package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// ObservePiFilteredRecoveryView additionally binds committed directory
// recognition to the exact filtered selection and source paths in a recomputed
// approval fingerprint. It does not establish durable journal provenance.
func ObservePiFilteredRecoveryView(root *os.Root, relative string, manifest *state.Manifest, input ApprovalInput) (securefs.Observation, error) {
	view, err := canonicalPiSkillView(input.PiSkillView)
	if err != nil || view == nil || view.Mode != "filtered" {
		return securefs.Observation{}, fmt.Errorf("filtered Pi view fingerprint input is required")
	}
	if root == nil || root.Name() != view.StateRoot || filepath.Join(root.Name(), filepath.FromSlash(relative)) != view.Path {
		return securefs.Observation{}, fmt.Errorf("recovery directory does not match the filtered Pi view")
	}
	rootIdentity, err := securefs.RootIdentity(root)
	if err != nil || rootIdentity != view.StateRootIdentity {
		return securefs.Observation{}, fmt.Errorf("state root identity does not match reviewed Pi view")
	}
	piRoot, err := os.OpenRoot(view.TargetRoot)
	if err != nil {
		return securefs.Observation{}, fmt.Errorf("Pi target root cannot be opened: %w", err)
	}
	defer piRoot.Close()
	piIdentity, identityErr := securefs.RootIdentity(piRoot)
	if identityErr != nil || piIdentity != view.TargetRootIdentity {
		return securefs.Observation{}, fmt.Errorf("Pi target root identity does not match reviewed view")
	}
	shared, conflict := piSharedRootExposure(view.SourcePath, view.TargetRoot, view.Path)
	if conflict != nil || shared.Path != view.SharedSkillRoot || shared.ResolvedPath != view.SharedRootResolved || shared.Identity != view.SharedRootIdentity || shared.SnapshotSHA256 != view.SharedRootSnapshot {
		return securefs.Observation{}, fmt.Errorf("Pi shared discovery precondition does not match reviewed view")
	}
	planID, err := ApprovalID(input)
	if err != nil {
		return securefs.Observation{}, err
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return securefs.Observation{}, err
	}
	parsed, err := state.ParseManifest(data)
	if err != nil {
		return securefs.Observation{}, err
	}
	settings, _, settingsConflict, err := inspectPiSettings(piRoot, &parsed, view.Path, view.Portable)
	if err != nil || settingsConflict != nil {
		return securefs.Observation{}, fmt.Errorf("committed Pi settings cannot be verified")
	}
	settingsHash := settings.BeforeSHA256
	if settingsHash == "" {
		settingsHash = "absent"
	}
	if settingsHash != view.SettingsAfter || (len(view.Portable) > 0 && settings.Action != "unchanged") || (len(view.Portable) == 0 && settings.Action != "not_needed" && settings.Action != "unchanged") {
		return securefs.Observation{}, fmt.Errorf("committed Pi settings differ from reviewed result")
	}
	exposure, err := inspectPiExposure(piRoot, view.SourcePath, view.Path, view.Portable, &settings)
	if err != nil || exposure != nil {
		return securefs.Observation{}, fmt.Errorf("committed Pi discovery cannot be verified")
	}
	actualView := *view
	actualView.ConfiguredDiscovery = settings.ConfiguredDiscovery
	actualView.ConfiguredEntriesInspected = settings.ConfiguredEntriesInspected
	actualViewCanonical, err := canonicalPiSkillView(&actualView)
	if err != nil || !reflect.DeepEqual(actualViewCanonical.ConfiguredDiscovery, view.ConfiguredDiscovery) {
		return securefs.Observation{}, fmt.Errorf("configured Pi discovery changed since review")
	}
	for _, parent := range []string{filepath.Join(view.StateRoot, "pi-filtered"), filepath.Dir(view.Path)} {
		var record *state.OwnedEntry
		for i := range parsed.Entries {
			if parsed.Entries[i].Destination == parent {
				record = &parsed.Entries[i]
				break
			}
		}
		if record == nil || record.Kind != "directory" {
			return securefs.Observation{}, fmt.Errorf("filtered-view parent ownership is missing")
		}
		rel, err := filepath.Rel(view.StateRoot, parent)
		if err != nil {
			return securefs.Observation{}, err
		}
		observed, err := ObserveDestination(root, filepath.ToSlash(rel), false)
		if err != nil || !observed.Exists || !state.MatchesOwned(record, observed.Object) {
			return securefs.Observation{}, fmt.Errorf("filtered-view parent ownership changed")
		}
	}
	wanted := map[string]string{}
	for _, name := range view.Portable {
		wanted[filepath.Join(view.Path, name)] = filepath.Join(view.SourcePath, name)
	}
	found := map[string]bool{}
	for _, entry := range parsed.Entries {
		if !contains(targetPathKey(view.Path), targetPathKey(entry.Destination)) || entry.Destination == view.Path {
			continue
		}
		target, ok := wanted[entry.Destination]
		if !ok || entry.Kind != "link" || entry.Target != target || found[entry.Destination] {
			return securefs.Observation{}, fmt.Errorf("committed filtered view differs from reviewed selection")
		}
		found[entry.Destination] = true
	}
	if len(found) != len(wanted) {
		return securefs.Observation{}, fmt.Errorf("committed filtered view lacks reviewed skills")
	}
	observation, err := ObserveRecoveryOwnedDirectory(root, relative, manifest)
	if err != nil {
		return observation, err
	}
	if observation.DirectoryOwnedContentsVerified {
		observation.DirectoryPlanID = planID
	}
	return observation, nil
}
