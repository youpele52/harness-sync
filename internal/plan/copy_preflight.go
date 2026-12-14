package plan

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"harness-sync/internal/state"
)

type CopyTreePreflight struct {
	Directories      []DirectoryIntent `json:"directories"`
	Intents          IntentPreview     `json:"intents"`
	StaleDirectories []string          `json:"stale_directories"`
	Warnings         []string          `json:"warnings"`
	ReadyForApply    bool              `json:"ready_for_apply"`
}

// PreflightWindowsCopyTree is a pure decision helper. Observations and records
// must be collected without following links and revalidated under lock; this
// function does not verify completeness, ACLs, native capability or consent.
func PreflightWindowsCopyTree(sourceRoot, targetRoot string, snapshot []Entry, mode WindowsSkillMode, owned []state.OwnedEntry, observed map[string]ObservedOutput, prune, skipUnrequested bool) (CopyTreePreflight, error) {
	result := CopyTreePreflight{Directories: []DirectoryIntent{}, StaleDirectories: []string{}, Warnings: []string{"non-authorizing candidate; target enumeration, native Windows capability, ownership provenance and journal are not verified"}}
	if prune && skipUnrequested {
		return result, fmt.Errorf("copy prune is unavailable while source promotion is unverified")
	}
	verifiedMode, err := PreviewWindowsSkillMode(mode.Capability)
	if err != nil || verifiedMode.Mode != "copy" || mode.Mode != "copy" || mode.ReadyForApply || mode.Capability.DestinationRoot != filepath.Dir(targetRoot) {
		return result, fmt.Errorf("verified target-specific copy capability is required")
	}
	candidate, err := PlanWindowsCopyTree(sourceRoot, targetRoot, snapshot)
	if err != nil {
		return result, err
	}
	wantedDirs, wantedFiles := map[string]bool{}, map[string]bool{}
	wantedFileKeys := map[string]string{}
	for _, item := range candidate.Directories {
		wantedDirs[item.Destination] = true
	}
	desired := make([]DesiredOutput, 0, len(candidate.Files))
	for _, item := range candidate.Files {
		wantedFiles[item.Destination] = true
		wantedFileKeys[strings.ToLower(item.Destination)] = item.Destination
		desired = append(desired, DesiredOutput{Destination: item.Destination, Kind: "copy", Value: item.ContentSHA256})
	}
	dirRecords := map[string]state.OwnedEntry{}
	fileRecords := []state.OwnedEntry{}
	ownedKeys := map[string]bool{}
	for _, record := range owned {
		if !filepath.IsAbs(record.Destination) || filepath.Clean(record.Destination) != record.Destination {
			return result, fmt.Errorf("invalid owned copy destination")
		}
		key := strings.ToLower(record.Destination)
		if !contains(strings.ToLower(targetRoot), key) {
			continue
		}
		if ownedKeys[key] {
			return result, fmt.Errorf("duplicate or case-ambiguous copy ownership")
		}
		ownedKeys[key] = true
		if wanted, exists := wantedFileKeys[key]; exists && wanted != record.Destination {
			return result, fmt.Errorf("copy file ownership alias is ambiguous")
		}
		if record.Kind == "directory" {
			if _, duplicate := dirRecords[key]; duplicate {
				return result, fmt.Errorf("duplicate copy directory ownership")
			}
			dirRecords[key] = record
			continue
		}
		if record.Kind != "copy" && record.Kind != "file" && record.Kind != "link" {
			return result, fmt.Errorf("unsupported ownership kind in copy tree")
		}
		if skipUnrequested && !wantedFiles[record.Destination] {
			continue
		}
		fileRecords = append(fileRecords, record)
	}
	conflicts := []IntentConflict{}
	absentDirectories := []string{}
	for _, item := range candidate.Directories {
		actual, exists := observed[item.Destination]
		if !exists {
			return result, fmt.Errorf("missing directory observation: %s", item.Destination)
		}
		for _, parent := range absentDirectories {
			if actual.Exists && contains(strings.ToLower(parent), strings.ToLower(item.Destination)) {
				return result, fmt.Errorf("copy observation exists beneath an absent directory")
			}
		}
		record, hasOwner := dirRecords[strings.ToLower(item.Destination)]
		if hasOwner && record.Destination != item.Destination {
			return result, fmt.Errorf("copy directory ownership alias is ambiguous")
		}
		if !actual.Exists {
			absentDirectories = append(absentDirectories, item.Destination)
			if hasOwner {
				conflicts = append(conflicts, IntentConflict{Destination: item.Destination, Reason: "owned copy directory is missing"})
			} else {
				result.Directories = append(result.Directories, DirectoryIntent{Destination: item.Destination, Precondition: "absent"})
			}
		} else if !hasOwner || !state.MatchesOwned(&record, actual.Object) {
			conflicts = append(conflicts, IntentConflict{Destination: item.Destination, Reason: "copy directory is unowned or ownership has drifted"})
		}
	}
	for _, item := range candidate.Files {
		actual, exists := observed[item.Destination]
		if !exists {
			return result, fmt.Errorf("missing file observation: %s", item.Destination)
		}
		for _, parent := range absentDirectories {
			if actual.Exists && contains(strings.ToLower(parent), strings.ToLower(item.Destination)) {
				return result, fmt.Errorf("copy observation exists beneath an absent directory")
			}
		}
	}
	for _, record := range dirRecords {
		if wantedDirs[record.Destination] || skipUnrequested {
			continue
		}
		actual, exists := observed[record.Destination]
		if !exists {
			return result, fmt.Errorf("missing stale directory observation")
		}
		result.StaleDirectories = append(result.StaleDirectories, record.Destination)
		if actual.Exists && !state.MatchesOwned(&record, actual.Object) {
			conflicts = append(conflicts, IntentConflict{Destination: record.Destination, Reason: "stale copy directory ownership has drifted"})
		}
	}
	result.Intents, err = BuildIntents(desired, fileRecords, observed, prune, false)
	if err != nil {
		return result, err
	}
	result.Intents.Conflicts = append(result.Intents.Conflicts, conflicts...)
	if prune {
		for i := range result.Intents.Operations {
			if result.Intents.Operations[i].Action == "remove" {
				result.Intents.Operations[i].RequiresReviewedPlan = true
				result.Intents.RequiresReviewedPlan = true
			}
		}
	}
	result.Intents.Blocked = len(result.Intents.Conflicts) > 0
	sort.Slice(result.Intents.Conflicts, func(i, j int) bool {
		a, b := result.Intents.Conflicts[i], result.Intents.Conflicts[j]
		if a.Destination != b.Destination {
			return a.Destination < b.Destination
		}
		return strings.Compare(a.Reason, b.Reason) < 0
	})
	sort.Strings(result.StaleDirectories)
	if len(result.StaleDirectories) > 0 {
		result.Warnings = append(result.Warnings, "stale directories are not removed; emptiness and independent ownership require separate verification")
	}
	return result, nil
}
