package plan

func linkCapabilityWarning(platform string, desired []DesiredOutput) string {
	if platform != "windows" {
		return ""
	}
	for _, output := range desired {
		if output.Kind == "link" {
			return "Windows symlink capability is not verified; this diagnostic models links, while normal sync uses verified copies"
		}
	}
	return ""
}

// PublicationBlocker describes an unresolved operation, not a harness capability.
type PublicationBlocker struct {
	OS     string `json:"os"`
	Kind   string `json:"kind"`
	Action string `json:"action"`
	Reason string `json:"reason"`
}
