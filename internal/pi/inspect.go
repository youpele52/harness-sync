// Package pi contains passive Pi-specific inspection helpers.
package pi

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"harness-sync/internal/jsoncheck"
)

// ExtensionEvidence only describes Pi's user settings packages array. It is
// never proof that the extension is installed, enabled, compatible or loaded.
type ExtensionEvidence struct {
	Status       string `json:"status"`
	CheckedScope string `json:"checked_scope"`
	Version      string `json:"version"`
	Message      string `json:"message"`
}

func InspectExtension(configRoot string) ExtensionEvidence {
	evidence, _, _, _ := InspectExtensionWithSettings(configRoot)
	return evidence
}

// InspectExtensionWithSettings returns the same observed settings bytes used
// for the extension evidence, so a preview does not mix separate reads.
func InspectExtensionWithSettings(configRoot string) (ExtensionEvidence, []byte, bool, error) {
	settings := filepath.Join(configRoot, "settings.json")
	result := ExtensionEvidence{Status: "not_checked", CheckedScope: settings, Message: "extension not verified; user settings packages not checked"}
	data, exists, err := ReadSettings(configRoot)
	if err != nil {
		result.Message = "extension not verified; " + err.Error()
		return result, nil, false, err
	}
	return InspectExtensionData(configRoot, data, exists), data, exists, nil
}

// InspectExtensionData classifies already-read settings without launching Pi.
func InspectExtensionData(configRoot string, data []byte, exists bool) ExtensionEvidence {
	result := ExtensionEvidence{Status: "not_checked", CheckedScope: filepath.Join(configRoot, "settings.json"), Message: "extension not verified; user settings packages not checked"}
	if !exists {
		result.Status = "not_found_in_checked_locations"
		result.Message = "extension not verified; not found in checked user settings; other locations not checked"
		return result
	}
	return inspectPackages(data, result)
}

func inspectPackages(data []byte, result ExtensionEvidence) ExtensionEvidence {
	var object map[string]json.RawMessage
	if json.Unmarshal(data, &object) != nil || object == nil {
		result.Message = "extension not verified; user settings is not a JSON object"
		return result
	}
	if !uniqueKeys(data) {
		result.Message = "extension not verified; user settings has invalid encoding, ambiguous values, or duplicate keys"
		return result
	}
	raw, exists := object["packages"]
	if !exists {
		result.Status = "not_found_in_checked_locations"
		result.Message = "extension not verified; not found in checked user settings packages; other locations not checked"
		return result
	}
	var entries []json.RawMessage
	if json.Unmarshal(raw, &entries) != nil || string(raw) == "null" {
		result.Message = "extension not verified; user settings packages is not a supported array"
		return result
	}
	unknown := false
	for _, entry := range entries {
		var pkg string
		if json.Unmarshal(entry, &pkg) != nil {
			unknown = true
			continue
		}
		version, matches := strings.CutPrefix(pkg, "npm:pi-subagents")
		if matches && (version == "" || strings.HasPrefix(version, "@")) {
			result.Status = "unverified"
			result.Message = "extension referenced in user settings; installation, compatibility and native recognition not verified"
			if len(version) > 1 && len(version) < 128 && version[0] == '@' && validVersion(version[1:]) {
				result.Version = version[1:]
			}
			return result
		}
	}
	if unknown {
		result.Message = "extension not verified; some user settings package entries were not inspected"
		return result
	}
	result.Status = "not_found_in_checked_locations"
	result.Message = "extension not verified; not found in checked user settings packages; other locations not checked"
	return result
}

func uniqueKeys(data []byte) bool {
	return jsoncheck.Validate(data) == nil
}

func validVersion(value string) bool {
	for _, ch := range value {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || strings.ContainsRune(".-+", ch)) {
			return false
		}
	}
	return value != ""
}

// Scope explains the narrowly inspected location without asserting global absence.
func (e ExtensionEvidence) Scope() string {
	return fmt.Sprintf("user settings packages: %s", e.CheckedScope)
}
