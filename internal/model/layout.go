package model

// AgentDir is the user collection, never a path supplied by a definition.
func AgentDir(harness string) string {
	if harness == "droid" {
		return "droids"
	}
	return "agents"
}

// OfflineAdapter identifies opt-in adapters awaiting native permission tests.
func OfflineAdapter(harness string) bool { return harness == "droid" || harness == "kiro" }
