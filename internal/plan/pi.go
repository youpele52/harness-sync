package plan

import (
	"fmt"
	"path/filepath"
	"sort"
)

// PiCapability describes a named native-recognition check. Callers must only
// use status verified after validating the exact supported Pi and extension pair.
type PiCapability struct {
	Status           string `json:"status"`
	PiVersion        string `json:"pi_version"`
	ExtensionVersion string `json:"extension_version"`
	Platform         string `json:"platform"`
	CheckedScope     string `json:"checked_scope"`
	Evidence         string `json:"evidence"`
}

// VerifiedPiCapability has no production constructor until a named native
// recognition check is implemented. Fixture tests may construct it internally.
type VerifiedPiCapability struct{ capability PiCapability }

// PiAgentPreview is an isolated planning decision, not proof of installation
// or authorization to write. Skill planning is intentionally independent.
type PiAgentPreview struct {
	Status        string       `json:"status"`
	Destination   string       `json:"destination"`
	Agents        []string     `json:"agents"`
	Reason        string       `json:"reason"`
	Capability    PiCapability `json:"capability"`
	SetupGuidance []string     `json:"setup_guidance"`
}

func PreviewPiAgents(capability PiCapability, prepare bool, destination string, agents []string) (PiAgentPreview, error) {
	if !filepath.IsAbs(destination) {
		return PiAgentPreview{}, fmt.Errorf("absolute Pi agent destination is required")
	}
	if capability.Status == "" {
		capability.Status = "not_checked"
	}
	switch capability.Status {
	case "verified", "unverified", "not_checked", "not_found_in_checked_locations", "unsupported":
	default:
		return PiAgentPreview{}, fmt.Errorf("invalid Pi capability status")
	}
	if capability.Status == "not_found_in_checked_locations" && capability.CheckedScope == "" {
		return PiAgentPreview{}, fmt.Errorf("checked locations are required for a not-found result")
	}
	if capability.Status == "unsupported" && (capability.CheckedScope == "" || capability.Evidence == "") {
		return PiAgentPreview{}, fmt.Errorf("unsupported status requires scope and evidence")
	}
	if capability.Status == "verified" && (capability.PiVersion == "" || capability.ExtensionVersion == "" || capability.Platform == "" || capability.CheckedScope == "" || capability.Evidence == "") {
		return PiAgentPreview{}, fmt.Errorf("verified Pi capability requires version, platform, scope and recognition evidence")
	}
	ordered := append([]string{}, agents...)
	sort.Strings(ordered)
	for i, name := range ordered {
		if !portableName.MatchString(name) || (i > 0 && ordered[i-1] == name) {
			return PiAgentPreview{}, fmt.Errorf("invalid or duplicate Pi agent")
		}
	}
	preview := PiAgentPreview{Destination: destination, Agents: ordered, Capability: capability, SetupGuidance: []string{}}
	if capability.Status != "verified" {
		preview.SetupGuidance = []string{
			"Inspect the exact Pi and npm:pi-subagents versions and whether the extension is enabled; settings references alone do not prove loading.",
			"Review https://github.com/nicobailon/pi-subagents/blob/main/docs/agents.md and verify agent recognition and delegation in an isolated fixture.",
			"Extension installation or bootstrap is separately opt-in and is never performed by detection, preview, or normal sync.",
		}
	}
	switch {
	case capability.Status == "verified":
		preview.Status = "verified"
		preview.Reason = "native recognition verified for the stated Pi and extension pair; ownership and destination checks are still required"
	case prepare:
		preview.Status = "prepare_unverified"
		preview.Reason = "extension not verified; preparing definitions does not verify loading or delegation and does not install an extension"
	default:
		preview.Status = "skipped"
		preview.Reason = "extension not verified; agent definitions skipped by default; supported skills are planned independently"
	}
	return preview, nil
}
