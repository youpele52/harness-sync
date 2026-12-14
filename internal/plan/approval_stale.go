package plan

import (
	"encoding/json"
	"fmt"
	"sort"

	"harness-sync/internal/state"
)

func canonicalStaleRecords(records []state.OwnedEntry, input ApprovalInput) ([]state.OwnedEntry, error) {
	result := append([]state.OwnedEntry{}, records...)
	if len(result) == 0 {
		return result, nil
	}
	if input.SkipUnrequested {
		return nil, fmt.Errorf("stale classification is unavailable for incomplete source promotion")
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Destination < result[j].Destination })
	for _, record := range result {
		covered := false
		for _, destination := range input.Destinations {
			if contains(targetPathKey(destination.Path), targetPathKey(record.Destination)) {
				covered = true
				break
			}
		}
		if !covered {
			return nil, fmt.Errorf("stale ownership record is outside declared destinations")
		}
		for _, op := range input.Operations {
			if targetPathKey(op.Destination) == targetPathKey(record.Destination) && (op.Destination != record.Destination || op.Action != "delete") {
				return nil, fmt.Errorf("stale ownership record conflicts with desired operation")
			}
		}
	}
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: "approval-validation", LastTransaction: "approval-validation", LastAppliedSource: input.Source, LastAppliedRoots: []state.SourceRoot{{Path: input.SourceRoot, Identity: input.SourceRootIdentity}}, Entries: result}
	data, err := json.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	if _, err := state.ParseManifest(data); err != nil {
		return nil, err
	}
	return result, nil
}
