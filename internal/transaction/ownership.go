package transaction

import (
	"fmt"
	"reflect"
	"runtime"
	"strings"

	"harness-sync/internal/state"
)

func validateOwnership(request Request, journal state.Journal, prior *state.Manifest) error {
	records := map[string]state.OwnedEntry{}
	if prior != nil {
		for _, record := range prior.Entries {
			records[ownershipKey(record.Destination)] = record
		}
	}
	for _, stale := range request.Input.StaleRecords {
		record, exists := records[ownershipKey(stale.Destination)]
		if !exists || !reflect.DeepEqual(record, stale) {
			return fmt.Errorf("reviewed stale ownership differs from manifest")
		}
	}
	for _, op := range journal.Operations {
		if op.Action == "delete" && !request.Input.Prune {
			return fmt.Errorf("delete requires reviewed prune intent")
		}
		record, exists := records[ownershipKey(op.Destination)]
		if exists && record.Destination != op.Destination {
			return fmt.Errorf("destination ownership alias is ambiguous")
		}
		if op.Action == "create" {
			continue
		}
		if !exists {
			return fmt.Errorf("replacement or deletion requires owned destination")
		}
		expected := state.OwnedEntry{Destination: op.Destination, Kind: op.Precondition.Kind, Identity: op.Precondition.Identity, Target: op.Precondition.Target, ContentSHA256: op.Precondition.ContentSHA256}
		if !state.MatchesOwned(&record, expected) {
			return fmt.Errorf("destination ownership precondition differs from manifest")
		}
	}
	return nil
}

func ownershipKey(path string) string {
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(path)
	}
	return path
}
