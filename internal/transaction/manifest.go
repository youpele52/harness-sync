package transaction

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"

	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func manifestDigest(manifest state.Manifest) (string, error) {
	data, err := json.Marshal(manifest)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum), nil
}

func remainingStale(request Request, manifest *state.Manifest) []string {
	present := map[string]bool{}
	if manifest != nil {
		for _, record := range manifest.Entries {
			present[record.Destination] = true
		}
	}
	result := []string{}
	for _, record := range request.Input.StaleRecords {
		if present[record.Destination] {
			result = append(result, record.Destination)
		}
	}
	sort.Strings(result)
	return result
}

func sameAppliedSource(prior *state.Manifest, request Request) bool {
	if prior == nil || prior.LastAppliedSource != request.Input.Source || len(prior.LastAppliedRoots) != len(request.SourceRoots) {
		return false
	}
	roots := map[string]string{}
	for _, root := range prior.LastAppliedRoots {
		roots[root.Path] = root.Identity
	}
	for _, root := range request.SourceRoots {
		if roots[root.Path] != root.Identity {
			return false
		}
	}
	return true
}

func validatePrior(prior *state.Manifest, journal state.Journal) (*state.Manifest, error) {
	if prior == nil {
		if journal.ManifestGeneration != "absent" {
			return nil, fmt.Errorf("expected manifest is missing")
		}
		return nil, nil
	}
	data, err := json.Marshal(prior)
	if err != nil {
		return nil, err
	}
	parsed, err := state.ParseManifest(data)
	if err != nil {
		return nil, err
	}
	if parsed.Generation != journal.ManifestGeneration || parsed.LastTransaction == journal.Transaction {
		return nil, fmt.Errorf("manifest precondition or transaction is stale")
	}
	return &parsed, nil
}

func buildManifest(request Request, journal state.Journal, prior *state.Manifest, backend Backend) (state.Manifest, error) {
	records := map[string]state.OwnedEntry{}
	if prior != nil {
		for _, record := range prior.Entries {
			records[record.Destination] = record
		}
	}
	for _, op := range journal.Operations {
		actual, err := backend.ObserveDestination(op)
		if err != nil {
			return state.Manifest{}, err
		}
		if op.Action == "delete" {
			if actual.Kind != "absent" {
				return state.Manifest{}, fmt.Errorf("deleted destination remains: %s", op.Destination)
			}
			delete(records, op.Destination)
			continue
		}
		if op.StagedIdentity == "" || actual.Identity != op.StagedIdentity || !matchesResult(op, actual) {
			return state.Manifest{}, fmt.Errorf("installed result does not match staged identity: %s", op.Destination)
		}
		record := state.OwnedEntry{Destination: op.Destination, Kind: op.Kind, Identity: actual.Identity}
		switch op.Kind {
		case "link":
			record.Target = op.Desired
		case "file", "copy":
			record.ContentSHA256 = op.Desired
		case "directory":
		default:
			return state.Manifest{}, fmt.Errorf("unsupported manifest result kind")
		}
		records[op.Destination] = record
	}
	entries := make([]state.OwnedEntry, 0, len(records))
	for _, record := range records {
		entries = append(entries, record)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Destination < entries[j].Destination })
	manifest := state.Manifest{ManagedBy: "harness-sync", Version: 1, Generation: request.NextGeneration, LastTransaction: journal.Transaction, LastAppliedSource: request.Input.Source, LastAppliedRoots: append([]state.SourceRoot{}, request.SourceRoots...), Entries: entries}
	data, err := json.Marshal(manifest)
	if err != nil {
		return state.Manifest{}, err
	}
	return state.ParseManifest(data)
}

func matchesResult(op state.JournalOperation, actual securefs.Observation) bool {
	switch op.Kind {
	case "directory":
		return actual.Kind == "directory"
	case "file", "copy":
		return actual.Kind == "file" && actual.ContentSHA256 == op.Desired
	case "link":
		if actual.Kind != "link" || actual.LinkTarget == "" {
			return false
		}
		target := actual.LinkTarget
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(op.Destination), target)
		}
		return filepath.Clean(target) == op.Desired
	default:
		return false
	}
}
