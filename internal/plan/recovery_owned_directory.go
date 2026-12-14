package plan

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

// ObserveRecoveryOwnedDirectory verifies that every descendant is represented
// by the supplied manifest and still matches no-follow identity/content. It is
// an observation only; callers must verify manifest provenance under the lock.
func ObserveRecoveryOwnedDirectory(root *os.Root, relative string, manifest *state.Manifest) (securefs.Observation, error) {
	observation, err := ObserveRecoveryDirectory(root, relative)
	if err != nil || observation.Kind != "directory" || manifest == nil {
		return observation, err
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return securefs.Observation{}, err
	}
	parsed, err := state.ParseManifest(data)
	if err != nil {
		return securefs.Observation{}, err
	}
	directory := filepath.Join(root.Name(), filepath.FromSlash(relative))
	rootKey := targetPathKey(directory)
	records := map[string]state.OwnedEntry{}
	for _, record := range parsed.Entries {
		key := targetPathKey(record.Destination)
		if contains(rootKey, key) {
			records[key] = record
		}
	}
	record, ok := records[rootKey]
	observedRoot := state.OwnedEntry{Destination: directory, Kind: "directory", Identity: observation.Identity}
	if !ok || record.Destination != directory || !state.MatchesOwned(&record, observedRoot) {
		return observation, nil
	}
	visited := map[string]bool{rootKey: true}
	valid, err := verifyRecoveryChildren(root, relative, observation.Identity, records, visited, 0)
	if err != nil {
		return securefs.Observation{}, err
	}
	if !valid || len(visited) != len(records) {
		return observation, nil
	}
	sum := sha256.Sum256(data)
	observation.DirectoryOwnedContentsVerified = true
	observation.DirectoryManifestSHA256 = fmt.Sprintf("%x", sum)
	return observation, nil
}

func verifyRecoveryChildren(root *os.Root, relative, expectedIdentity string, records map[string]state.OwnedEntry, visited map[string]bool, depth int) (bool, error) {
	if depth > 64 {
		return false, fmt.Errorf("owned directory nesting exceeds limit")
	}
	entry, err := securefs.OpenSnapshotEntry(root, relative, true)
	if err != nil {
		return false, err
	}
	defer entry.Close()
	identity, err := entry.Identity()
	if err != nil || identity != expectedIdentity {
		return false, fmt.Errorf("owned directory changed while opening")
	}
	children, err := entry.File().ReadDir(-1)
	if err != nil {
		return false, err
	}
	for _, child := range children {
		childRelative := filepath.ToSlash(filepath.Join(filepath.FromSlash(relative), child.Name()))
		destination := filepath.Join(root.Name(), filepath.FromSlash(childRelative))
		key := targetPathKey(destination)
		record, ok := records[key]
		if !ok || record.Destination != destination || visited[key] {
			return false, nil
		}
		observed, err := ObserveDestination(root, childRelative, record.Kind == "copy")
		if err != nil {
			return false, err
		}
		if !observed.Exists || !state.MatchesOwned(&record, observed.Object) {
			return false, nil
		}
		visited[key] = true
		if record.Kind == "directory" {
			valid, err := verifyRecoveryChildren(root, childRelative, record.Identity, records, visited, depth+1)
			if err != nil || !valid {
				return valid, err
			}
		}
	}
	if err := entry.Finish(); err != nil {
		return false, err
	}
	return true, nil
}
