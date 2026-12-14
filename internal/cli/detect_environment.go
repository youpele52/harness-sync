package cli

import "runtime"

func detectionRootEnvironment(harness string) string {
	switch harness {
	case "opencode":
		return "XDG_CONFIG_HOME"
	case "claude-code":
		return "CLAUDE_CONFIG_DIR"
	case "codex":
		return "CODEX_HOME"
	case "pi":
		return "PI_CODING_AGENT_DIR"
	case "gemini":
		return "GEMINI_CLI_HOME"
	case "copilot":
		return "COPILOT_HOME"
	case "devin-local":
		if runtime.GOOS == "windows" {
			return "APPDATA"
		}
	}
	return ""
}
