package plan

import (
	"encoding/hex"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"harness-sync/internal/state"
)

// DesiredOutput describes a native target object. For links, Value is the
// absolute target; for files and copies, Value is the lowercase SHA-256.
type DesiredOutput struct {
	Destination string `json:"destination"`
	Kind        string `json:"kind"`
	Value       string `json:"value"`
}

// ObservedOutput must be collected with platform-appropriate no-follow and
// identity checks. An explicit observation is required even for absence.
type ObservedOutput struct {
	Exists bool
	Object state.OwnedEntry
}

type IntentPrecondition struct {
	Kind          string `json:"kind"`
	Identity      string `json:"identity,omitempty"`
	Target        string `json:"target,omitempty"`
	ContentSHA256 string `json:"content_sha256,omitempty"`
}

type Intent struct {
	Target               string             `json:"target,omitempty"`
	Action               string             `json:"action"`
	RequiresReviewedPlan bool               `json:"requires_reviewed_plan,omitempty"`
	Destination          string             `json:"destination"`
	Kind                 string             `json:"kind"`
	Value                string             `json:"value,omitempty"`
	Precondition         IntentPrecondition `json:"precondition"`
}

type IntentConflict struct {
	Target      string `json:"target,omitempty"`
	Destination string `json:"destination"`
	Reason      string `json:"reason"`
}

type IntentPreview struct {
	Operations           []Intent         `json:"operations"`
	Unchanged            []string         `json:"unchanged"`
	Stale                []string         `json:"stale"`
	Conflicts            []IntentConflict `json:"conflicts"`
	Blocked              bool             `json:"blocked"`
	RequiresReviewedPlan bool             `json:"requires_reviewed_plan"`
}

// ReadyOperations returns proposed operations only when this helper recorded no
// conflicts. A caller still must complete all other preflight and authorization
// checks; this method alone never makes a plan safe to apply.
func (p IntentPreview) ReadyOperations() ([]Intent, error) {
	if p.Blocked || len(p.Conflicts) != 0 {
		return nil, fmt.Errorf("conflicts block all target operations")
	}
	if p.RequiresReviewedPlan {
		return nil, fmt.Errorf("inspection requires a reviewed plan and under-lock revalidation")
	}
	for _, operation := range p.Operations {
		if operation.RequiresReviewedPlan {
			return nil, fmt.Errorf("operation requires a reviewed plan and under-lock revalidation")
		}
	}
	return append([]Intent{}, p.Operations...), nil
}

// BuildIntents is a pure ownership decision helper, not a complete preflight
// or authorization. Callers must independently validate path overlap, parent
// components, manifest provenance, source promotion, observations and plan ID.
// allowRetarget represents a reviewed switch/migration intent, not proof that
// one has been approved. Conflicts block all operations at the caller.
func BuildIntents(desired []DesiredOutput, ownership []state.OwnedEntry, observed map[string]ObservedOutput, prune, allowRetarget bool) (IntentPreview, error) {
	result := IntentPreview{Operations: []Intent{}, Unchanged: []string{}, Stale: []string{}, Conflicts: []IntentConflict{}}
	wanted := map[string]DesiredOutput{}
	for _, item := range desired {
		if err := validateDesired(item); err != nil {
			return result, err
		}
		if _, exists := wanted[item.Destination]; exists {
			return result, fmt.Errorf("duplicate desired destination: %s", item.Destination)
		}
		wanted[item.Destination] = item
	}
	owned := map[string]state.OwnedEntry{}
	for _, entry := range ownership {
		if !filepath.IsAbs(entry.Destination) || filepath.Clean(entry.Destination) != entry.Destination || entry.Identity == "" {
			return result, fmt.Errorf("invalid ownership record")
		}
		if entry.Kind != "link" && entry.Kind != "file" && entry.Kind != "copy" {
			return result, fmt.Errorf("ownership kind %q needs a dedicated planner", entry.Kind)
		}
		value := entry.ContentSHA256
		if entry.Kind == "link" {
			value = entry.Target
		}
		if err := validateDesired(DesiredOutput{Destination: entry.Destination, Kind: entry.Kind, Value: value}); err != nil {
			return result, fmt.Errorf("invalid ownership record: %w", err)
		}
		if _, exists := owned[entry.Destination]; exists {
			return result, fmt.Errorf("duplicate ownership record: %s", entry.Destination)
		}
		owned[entry.Destination] = entry
	}
	desiredPaths := make([]string, 0, len(wanted))
	for destination := range wanted {
		desiredPaths = append(desiredPaths, destination)
	}
	sort.Strings(desiredPaths)
	for _, destination := range desiredPaths {
		item := wanted[destination]
		actual, ok := observed[destination]
		if !ok {
			return result, fmt.Errorf("missing destination observation: %s", destination)
		}
		record, hasOwner := owned[destination]
		if !actual.Exists {
			result.Operations = append(result.Operations, Intent{Action: "create", Destination: destination, Kind: item.Kind, Value: item.Value, Precondition: IntentPrecondition{Kind: "absent"}})
			continue
		}
		if !hasOwner || !state.MatchesOwned(&record, actual.Object) {
			result.Conflicts = append(result.Conflicts, IntentConflict{Destination: destination, Reason: "destination is unowned or ownership has drifted"})
			continue
		}
		if item.Kind != record.Kind {
			result.Conflicts = append(result.Conflicts, IntentConflict{Destination: destination, Reason: "owned object kind differs from desired kind"})
			continue
		}
		old := record.ContentSHA256
		if record.Kind == "link" {
			old = record.Target
		}
		if old == item.Value {
			result.Unchanged = append(result.Unchanged, destination)
			continue
		}
		if record.Kind == "link" && !allowRetarget {
			result.Conflicts = append(result.Conflicts, IntentConflict{Destination: destination, Reason: "link retarget requires an approved source switch or migration"})
			continue
		}
		result.Operations = append(result.Operations, Intent{Action: "update", Destination: destination, Kind: item.Kind, Value: item.Value, Precondition: recordPrecondition(record)})
	}
	ownedPaths := make([]string, 0, len(owned))
	for destination := range owned {
		ownedPaths = append(ownedPaths, destination)
	}
	sort.Strings(ownedPaths)
	for _, destination := range ownedPaths {
		record := owned[destination]
		if _, ok := wanted[destination]; ok {
			continue
		}
		actual, ok := observed[destination]
		if !ok {
			return result, fmt.Errorf("missing stale destination observation: %s", destination)
		}
		result.Stale = append(result.Stale, destination)
		if !actual.Exists {
			continue
		}
		if !state.MatchesOwned(&record, actual.Object) {
			result.Conflicts = append(result.Conflicts, IntentConflict{Destination: destination, Reason: "stale object ownership has drifted"})
			continue
		}
		if prune {
			result.Operations = append(result.Operations, Intent{Action: "remove", Destination: destination, Kind: record.Kind, Precondition: recordPrecondition(record)})
		}
	}
	sort.Slice(result.Operations, func(i, j int) bool { return result.Operations[i].Destination < result.Operations[j].Destination })
	sort.Strings(result.Unchanged)
	sort.Strings(result.Stale)
	sort.Slice(result.Conflicts, func(i, j int) bool { return result.Conflicts[i].Destination < result.Conflicts[j].Destination })
	result.Blocked = len(result.Conflicts) > 0
	return result, nil
}

func recordPrecondition(entry state.OwnedEntry) IntentPrecondition {
	return IntentPrecondition{Kind: entry.Kind, Identity: entry.Identity, Target: entry.Target, ContentSHA256: entry.ContentSHA256}
}

func validateDesired(item DesiredOutput) error {
	if !filepath.IsAbs(item.Destination) || filepath.Clean(item.Destination) != item.Destination {
		return fmt.Errorf("invalid desired destination")
	}
	switch item.Kind {
	case "link":
		if !filepath.IsAbs(item.Value) || filepath.Clean(item.Value) != item.Value {
			return fmt.Errorf("invalid desired link target")
		}
	case "file", "copy":
		if len(item.Value) != 64 {
			return fmt.Errorf("invalid desired content hash")
		}
		if _, err := hex.DecodeString(item.Value); err != nil || item.Value != strings.ToLower(item.Value) {
			return fmt.Errorf("invalid desired content hash")
		}
	default:
		return fmt.Errorf("unsupported desired kind %q", item.Kind)
	}
	return nil
}
