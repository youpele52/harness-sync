package cli

import "path/filepath"

// Candidate roots describe documented user-scope layouts, not observed
// loading behavior or verified override semantics.
func candidateRoots(name, configRoot, home string) (skills, agents, note string) {
	switch name {
	case "opencode", "claude-code", "pi", "grok", "antigravity", "muse", "copilot", "devin-local", "omp":
		skills, agents = filepath.Join(configRoot, "skills"), filepath.Join(configRoot, "agents")
	case "codex":
		skills, agents = filepath.Join(home, ".agents", "skills"), filepath.Join(configRoot, "agents")
	}
	switch name {
	case "pi":
		note = "agent discovery requires a verified compatible extension; configured and native discovery paths may differ"
	case "grok":
		note = "Grok also reads skills and agents from other harnesses' folders"
	case "devin-local":
		note = "Devin Local Desktop agent recognition remains unverified; legacy Windsurf is excluded"
	case "antigravity":
		note = "Antigravity also reads ~/.gemini and shared skill folders, which can take priority"
	case "muse":
		note = "Muse Code agent files cannot enforce delegation limits; settings control shared skill folders"
	case "omp":
		note = "omp settings and project folders can change which items load"
	default:
		note = "native discovery and any override semantics have not been verified"
	}
	return
}
