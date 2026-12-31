package plan

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"harness-sync/internal/pi"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

func inspectPiSettings(root *os.Root, manifest *state.Manifest, sourceSkills string, portable []string) (PiSettingsInspection, pi.ExtensionEvidence, *IntentConflict, error) {
	settingsPath := filepath.Join(root.Name(), "settings.json")
	result := PiSettingsInspection{Path: settingsPath, Action: "not_needed", UntouchedEntries: []string{}, UntouchedFields: []string{}, Reason: "no settings change is authorized by this inspection"}
	owner, err := piSettingsOwner(manifest, settingsPath)
	if err != nil {
		return result, pi.ExtensionEvidence{}, nil, err
	}
	parent, err := securefs.OpenParentNoFollow(root, "settings.json")
	if err != nil {
		return result, pi.ExtensionEvidence{}, nil, err
	}
	defer parent.Close()
	before, err := parent.Observe()
	if err != nil {
		return result, pi.ExtensionEvidence{}, nil, err
	}
	var data []byte
	exists := before.Kind != "absent"
	if exists {
		if before.Kind != "file" {
			return result, pi.ExtensionEvidence{}, nil, fmt.Errorf("Pi settings must be a real regular file")
		}
		data, err = parent.ReadRegular(1048576)
		if err != nil {
			return result, pi.ExtensionEvidence{}, nil, err
		}
		digest := sha256.Sum256(data)
		result.BeforeSHA256 = fmt.Sprintf("%x", digest)
		result.ObservedIdentity = before.Identity
		if result.BeforeSHA256 != before.ContentSHA256 {
			return result, pi.ExtensionEvidence{}, nil, fmt.Errorf("Pi settings changed while inspecting")
		}
	} else {
		data = []byte("{}")
	}
	after, err := parent.Observe()
	if err != nil || before.Kind != after.Kind || before.Identity != after.Identity || before.ContentSHA256 != after.ContentSHA256 {
		return result, pi.ExtensionEvidence{}, nil, fmt.Errorf("Pi settings changed while inspecting")
	}
	evidence := pi.InspectExtensionData(root.Name(), data, exists)
	var owned *pi.OwnedSkillEntry
	if owner != nil {
		if !exists || before.Kind != "file" || before.Identity == "" || !securefs.SameObject(owner.Identity, before.Identity) || owner.EntryIndex == nil {
			conflict := &IntentConflict{Destination: settingsPath, Reason: "Pi settings file identity or owned entry cannot be verified"}
			result.Action, result.Reason = "conflict", conflict.Reason
			return result, evidence, conflict, nil
		}
		owned = &pi.OwnedSkillEntry{Index: *owner.EntryIndex, Value: owner.EntryValue, Verified: true}
	}
	if len(portable) == 0 {
		if owned != nil {
			if _, err := pi.PreviewSkillSetting(data, owned, owned.Value); err != nil {
				conflict := &IntentConflict{Destination: settingsPath, Reason: "Pi owned settings entry drifted: " + err.Error()}
				result.Action, result.Reason = "conflict", conflict.Reason
				return result, evidence, conflict, nil
			}
			index := owned.Index
			result.OwnedIndex, result.OwnershipRecordMatches = &index, true
		}
		result.Reason = "no portable skills; Pi settings are left untouched"
		if owned != nil {
			equivalent, known, compareErr := equivalentPiSetting(owned.Value, sourceSkills)
			if compareErr != nil || !known {
				conflict := &IntentConflict{Destination: settingsPath, Reason: "owned Pi skill path equivalence is unverified"}
				result.Action, result.Reason = "conflict", conflict.Reason
				return result, evidence, conflict, nil
			}
			if !equivalent {
				result.Action, result.Before, result.Reason = "stale", owned.Value, "owned Pi skill path points elsewhere and remains untouched; a reviewed source switch is required"
			}
		}
		return result, evidence, nil, nil
	}
	chosenPath := sourceSkills
	if owned != nil {
		equivalent, known, compareErr := equivalentPiSetting(owned.Value, sourceSkills)
		if compareErr != nil || !known {
			conflict := &IntentConflict{Destination: settingsPath, Reason: "owned Pi skill path equivalence is unverified"}
			result.Action, result.Reason = "conflict", conflict.Reason
			return result, evidence, conflict, nil
		}
		if equivalent {
			chosenPath = owned.Value
		}
	} else {
		entries, readErr := pi.SkillEntries(data)
		if readErr != nil {
			return result, evidence, nil, fmt.Errorf("Pi settings skills cannot be inspected: %w", readErr)
		}
		unknown := false
		matched := false
		for _, entry := range entries {
			equivalent, known, compareErr := equivalentPiSetting(entry, sourceSkills)
			if compareErr != nil || !known {
				unknown = true
				continue
			}
			if equivalent {
				chosenPath, matched = entry, true
				break
			}
		}
		if unknown && !matched {
			conflict := &IntentConflict{Destination: settingsPath, Reason: "Pi skill path equivalence is unverified for one or more existing entries"}
			result.Action, result.Reason, result.UntouchedEntries = "conflict", conflict.Reason, entries
			return result, evidence, conflict, nil
		}
	}
	candidate, err := pi.PreviewSkillSetting(data, owned, chosenPath)
	if err != nil {
		conflict := &IntentConflict{Destination: settingsPath, Reason: "Pi settings entry cannot be safely inspected: " + err.Error()}
		result.Action, result.Reason = "conflict", conflict.Reason
		return result, evidence, conflict, nil
	}
	if owned != nil {
		index := owned.Index
		result.OwnedIndex, result.OwnershipRecordMatches = &index, true
	}
	result.Action, result.Before, result.After = candidate.Action, candidate.Before, candidate.After
	result.ExistingEquivalent = candidate.ExistingUnowned
	result.UntouchedEntries, result.UntouchedFields = candidate.OtherEntries, candidate.OtherFields
	if candidate.Action != "unchanged" {
		digest := sha256.Sum256(candidate.Result)
		result.AfterSHA256 = fmt.Sprintf("%x", digest)
	}
	if candidate.Action == "replace" {
		result.RequiresReviewedPlan = true
		result.Reason = "candidate owned-entry replacement requires a reviewed plan, backup, journal, and under-lock revalidation; record provenance is not established"
		return result, evidence, nil, nil
	}
	if candidate.ExistingUnowned {
		result.Reason = "equivalent unowned entry remains untouched and is not adopted"
	} else {
		result.Reason = "candidate only; settings identity, backup, journal and authorization must be revalidated before any change"
	}
	return result, evidence, nil, nil
}
