package cli

import (
	"fmt"
	"path/filepath"

	"harness-sync/internal/opencode"
	"harness-sync/internal/pi"
	"harness-sync/internal/plan"
)

type piSettingsIllustration struct {
	Path                  string   `json:"path"`
	Action                string   `json:"action"`
	Before                string   `json:"before"`
	After                 string   `json:"after"`
	ExistingEquivalent    bool     `json:"existing_equivalent"`
	UntouchedSkillEntries []string `json:"untouched_skill_entries"`
	UntouchedFields       []string `json:"untouched_fields"`
	Reason                string   `json:"reason"`
}

// piCandidatePreview is not an ownership-aware plan or an authorization.
type piCandidatePreview struct {
	Scope          string                 `json:"scope"`
	SkillSource    string                 `json:"skill_source"`
	PortableSkills []string               `json:"portable_skills"`
	ExcludedSkills []opencode.Exclusion   `json:"excluded_skills"`
	ExposureStatus string                 `json:"exposure_status"`
	Agents         plan.PiAgentPreview    `json:"agents"`
	Settings       piSettingsIllustration `json:"settings_illustration"`
	Warning        string                 `json:"warning"`
}

func previewPi(root, explicitPiRoot, statePath string, prepare bool, inventory opencode.Inventory, portability opencode.Portability) (*piCandidatePreview, error) {
	if explicitPiRoot != "" && !filepath.IsAbs(explicitPiRoot) {
		return nil, fmt.Errorf("Pi config root must be absolute")
	}
	piRoot, err := resolvePiRoot(explicitPiRoot)
	if err != nil {
		return nil, err
	}
	evidence, settingsData, exists, settingsErr := pi.InspectExtensionWithSettings(piRoot)
	capability := plan.PiCapability{Status: evidence.Status, ExtensionVersion: evidence.Version, CheckedScope: evidence.CheckedScope, Evidence: evidence.Message}
	agents, err := plan.PreviewPiAgents(capability, prepare, filepath.Join(piRoot, "agents"), inventory.Agents)
	if err != nil {
		return nil, err
	}
	skillSource := filepath.Join(root, "skills")
	settingsSkills := skillSource
	if len(portability.Excluded) > 0 {
		settingsSkills = plan.PiFilteredViewPath(statePath, piRoot)
	}
	settings := piSettingsIllustration{Path: filepath.Join(piRoot, "settings.json"), Action: "unavailable", Reason: "Illustration only: no ownership records were inspected; this is not an authorized settings change."}
	if settingsErr == nil {
		if !exists {
			settingsData = []byte("{}")
		}
		diff, diffErr := pi.PreviewSkillSetting(settingsData, nil, settingsSkills)
		if diffErr != nil {
			settings.Reason += " Settings could not be interpreted: " + diffErr.Error()
		} else {
			settings.Action, settings.Before, settings.After, settings.ExistingEquivalent = diff.Action, diff.Before, diff.After, diff.ExistingUnowned
			settings.UntouchedSkillEntries, settings.UntouchedFields = diff.OtherEntries, diff.OtherFields
		}
	} else {
		settings.Reason += " Settings could not be read: " + settingsErr.Error()
	}
	exposure := "native-discovery-not-verified"
	if len(portability.Excluded) > 0 {
		exposure = "filtered-view-candidate-not-verified"
		settings.Reason += " Excluded skills require an independently owned filtered view; existing settings entries and view ownership require a separate target inspection."
	}
	return &piCandidatePreview{Scope: "illustrative-only", SkillSource: skillSource, PortableSkills: append([]string{}, portability.Shared...), ExcludedSkills: append([]opencode.Exclusion{}, portability.Excluded...), ExposureStatus: exposure, Agents: agents, Settings: settings, Warning: "Not an ownership-aware plan: settings ownership, destination conflicts, journal and authorization have not been evaluated. No installation or writes were performed."}, nil
}
