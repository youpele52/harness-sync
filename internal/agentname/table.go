package agentname

import "maps"

// Checked says which version the names of each target come from, and how to
// check them again. Every supported target needs an entry, even without names.
var Checked = map[string]string{
	"claude":      "Claude Code 2.1.358: the init message of `claude -p --output-format stream-json`, and its documented commands. It loads `explore` beside its own `Explore`, and `plan` beside `Plan`, so those need no other name.",
	"opencode":    "OpenCode 2.6.7: `opencode debug agents` and `opencode api GET /api/skill`.",
	"codex":       "Codex 0.180.0: its subagent documentation and ~/.codex/skills/.system.",
	"pi":          "pi-subagents 0.65.0, which hs needs for Pi agents: its agents and skills folders.",
	"copilot":     "Copilot CLI 1.0.129: the definitions and builtin-skills folders of its package. Which of two equal names wins is not documented.",
	"devin-local": "Devin 3000.18: `devin skills list`. Its agents are subagent_explore and subagent_general, which no synced name can equal.",
	"antigravity": "Antigravity 1.6.5: `agy agents` and the skills it unpacks.",
	"grok":        "Grok Build 2.0.25: its user guide and `grok inspect`.",
	"muse":        "Muse Code 1.5.5: its built-in agents and `muse skills list --json`. User agents override built-ins.",
	"omp":         "omp: task/agents.ts and discovery/helpers.ts.",
	"droid":       "Factory Droid 1.42.0 baseline: Factory subagents documentation (built-ins and Mission helpers). Packaged inventory and skill names unverified.",
	"kiro":        "Kiro CLI V3 3.14.0 baseline: Kiro built-in agents documentation. Reserve workflow labels pending native verification; packaged skill names unverified.",
}

var builtin = Table{
	"droid": {
		Agent: merge(all(NativeAgent, "worker", "explorer"), all(ReservedName, "scrutiny-feature-reviewer", "user-testing-flow-validator")),
		Skill: {},
	},
	"kiro": {
		Agent: all(ReservedName, "default", "spec", "quick-spec", "bug-fix", "plan", "guide", "help", "introspect", "validation"),
		Skill: {},
	},
	"claude": {
		Agent: all(NativeAgent, "claude", "claude-code-guide", "general-purpose", "statusline-setup", "web-fetch"),
		Skill: merge(all(NativeSkill, "artifact-capabilities", "artifact-diagramming", "batch", "claude-api", "claude-approvals", "claude-in-chrome",
			"code-review", "dataviz", "debug", "deep-research", "design", "design-sync", "doctor", "eval-builder", "fewer-permission-prompts",
			"loop", "motion", "plugin-authoring", "run", "run-skill-generator", "simplify", "slides", "update-config", "verify", "whiteboard",
			"workflow-authoring"), all(ReservedName, "ship", "ship-local", "steward")),
	},
	"opencode": {
		Agent: merge(all(NativeAgent, "build", "plan", "general", "explore"), all(ReservedName, "compaction", "title", "summary")),
		Skill: all(NativeSkill, "browser", "opencode", "report"),
	},
	"codex": {
		Agent: all(NativeAgent, "default", "worker", "explorer"),
		Skill: all(NativeSkill, "create-statusline", "imagegen", "match-settings-to-the-task", "openai-docs", "review-agent", "skill-creator", "skill-installer"),
	},
	"pi": {
		Agent: merge(all(NativeAgent, "claude-code", "claude-code-writer", "codex-exec", "codex-exec-writer", "cursor-agent", "cursor-agent-writer",
			"delegate", "oracle", "researcher", "reviewer", "scout", "worker"), all(ReservedName, "advisor")),
		Skill: all(NativeSkill, "council-mode", "pi-subagents"),
	},
	"copilot": {
		Agent: all(NativeAgent, "code-review", "explore", "general-purpose", "rem-agent", "research", "rubber-duck", "security-review", "task"),
		Skill: all(NativeSkill, "customize-cloud-agent", "discover-resources", "github-pr-media", "pr-stack"),
	},
	"devin-local": {
		Skill: all(NativeSkill, "declarative-repo-setup", "devin-cli", "upload-secrets"),
	},
	"omp": {
		Agent: merge(all(NativeAgent, "scout", "reviewer", "security-reviewer", "task", "sonic"), all(ReservedName, "main", "sub")),
	},
	"antigravity": {
		Agent: merge(all(NativeAgent, "research", "browser", "image-generator"), all(ReservedName, "self")),
		Skill: all(NativeSkill, "agy-customizations", "antigravity-guide", "automation", "conversations", "mcp-app-development", "memory",
			"migrate-agent-settings", "migrate-workflows", "permissioned-github", "plugin", "run-workflow", "swarm", "theme", "ui-plugin-navigation"),
	},
	"muse": {
		Agent: all(NativeAgent, "general-purpose", "workflow-subagent"),
		Skill: all(NativeSkill, "3d-asset-generation", "blender", "browser-app-delivery", "browser-game", "create-plugin", "create-skill", "doctor",
			"durable-test-collateral", "game-3d-visuals", "gamedev", "git", "greenfield-project-scaffolding", "grill", "import", "manage-settings",
			"migrate", "plan", "python-env", "read-session", "requirements-clarification", "resume-claude", "resume-codex", "table-fit", "taste",
			"threejs", "visual-coding", "web3d", "workflow-authoring"),
	},
	"grok": {
		Agent: all(NativeAgent, "general-purpose", "explore", "plan", "grok-build", "grok-build-concise", "grok-build-plan",
			"grok-build-plan-no-subagents", "grok-build-ask-user", "grok-build-orchestrator", "codex", "opencode", "browser-use", "cursor"),
		Skill: all(NativeSkill, "build-with-ai", "code-review", "create-skill", "create-workflow", "docx", "imagine", "imagine-video",
			"learn", "long-running-background-tasks", "migrate-workflow", "pdf", "pptx", "resume-claude", "resume-codex",
			"resume-cursor", "resume-grok", "skill-design-principles", "statusline", "threejs-frame-conventions", "goal", "loop"),
	},
}

func all(reason string, names ...string) map[string]string {
	reasons := make(map[string]string, len(names))
	for _, name := range names {
		reasons[name] = reason
	}
	return reasons
}

func merge(sets ...map[string]string) map[string]string {
	result := map[string]string{}
	for _, set := range sets {
		maps.Copy(result, set)
	}
	return result
}
