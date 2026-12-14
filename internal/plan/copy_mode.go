package plan

import (
	"fmt"
	"path/filepath"
)

// WindowsLinkEvidence is a named observation, not proof of ownership or a
// substitute for an under-lock capability check on the actual destination.
type WindowsLinkEvidence struct {
	Status          string `json:"status"`
	Verified        bool   `json:"verified"`
	DestinationRoot string `json:"destination_root"`
	Evidence        string `json:"evidence"`
}

type WindowsSkillMode struct {
	Mode          string              `json:"mode"`
	Reason        string              `json:"reason"`
	Capability    WindowsLinkEvidence `json:"capability"`
	ReadyForApply bool                `json:"ready_for_apply"`
}

// PreviewWindowsSkillMode never probes or writes. Unknown capability does not
// authorize either links or a copy fallback.
func PreviewWindowsSkillMode(capability WindowsLinkEvidence) (WindowsSkillMode, error) {
	result := WindowsSkillMode{Mode: "blocked", Capability: capability, Reason: "link capability is not verified; no fallback is authorized"}
	if !filepath.IsAbs(capability.DestinationRoot) || filepath.Clean(capability.DestinationRoot) != capability.DestinationRoot {
		return result, fmt.Errorf("destination root must be clean and absolute")
	}
	switch capability.Status {
	case "unknown":
		if capability.Verified {
			return result, fmt.Errorf("unknown capability cannot be verified")
		}
	case "available", "unavailable":
		if !capability.Verified || capability.Evidence == "" {
			return result, nil
		}
		if capability.Status == "available" {
			result.Mode, result.Reason = "link", "verified link capability was reported; native and ownership checks remain required"
		} else {
			result.Mode, result.Reason = "copy", "verified link unavailability was reported; owned copies require native checks and refresh on the next sync"
		}
	default:
		return result, fmt.Errorf("invalid link capability status")
	}
	return result, nil
}
