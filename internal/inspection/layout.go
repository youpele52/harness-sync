package inspection

import (
	"os"
	"path/filepath"

	"harness-sync/internal/pathcheck"
	"harness-sync/internal/plan"
)

// OmpSettingsWarning covers user settings that this tool does not read.
const OmpSettingsWarning = "omp settings such as skills.enabled, skills.ignoredSkills and task.disabledAgents can hide synced items"

// Native discovery aliases are not additional write destinations.
type layout struct {
	roots                  []string
	skills, agents, suffix string
	capabilities           []plan.TargetCapability
	warnings               []string
}

func targetLayout(spec Target) (layout, error) {
	root := filepath.Clean(spec.Root)
	l := layout{roots: []string{root}, skills: filepath.Join(root, "skills"), agents: filepath.Join(root, "agents"), suffix: ".md"}
	l.warnings = []string{spec.Name + " native recognition and compatibility roots are not verified"}
	agentScope := "user"
	switch spec.Name {
	case "codex":
		l.skills = spec.SkillsRoot
		if l.skills == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return layout{}, err
			}
			l.skills = filepath.Join(home, ".agents", "skills")
		}
		l.skills = filepath.Clean(l.skills)
		l.suffix = ".toml"
		l.roots = []string{l.skills, l.agents}
	case "copilot", "cursor":
		l.warnings = append(l.warnings, "compatible shared skill and agent roots are not inspected for duplicates or precedence")
		if spec.Name == "copilot" {
			l.suffix = ".agent.md"
		} else {
			agentScope = "editor user; CLI home agents are unsupported"
			l.warnings = append(l.warnings, "Cursor CLI does not load user-scope agents; editor recognition is not verified")
		}
	case "opencode":
		l.warnings = append(l.warnings, "OpenCode native recognition and source promotion have not been verified")
	case "gemini":
		l.warnings = append(l.warnings, "Gemini agent feature enablement and shared .agents/skills precedence are not checked")
	case "devin-local":
		if err := pathcheck.RejectLegacyDevinRoot(root); err != nil {
			return layout{}, err
		}
		l.warnings = append(l.warnings, "current Devin Local Desktop identity and agent recognition are not verified")
	case "omp":
		l.warnings = append(l.warnings, OmpSettingsWarning)
	}
	l.capabilities = []plan.TargetCapability{
		{Target: spec.Name, Artifact: "skills", Status: "not_checked", Scope: "user", Evidence: "native skill recognition not checked"},
		{Target: spec.Name, Artifact: "agents", Status: "not_checked", Scope: agentScope, Evidence: "native agent recognition and effective permissions not checked"},
	}
	return l, nil
}

// OutputPaths shares the native user layout between inspection and sync.
func OutputPaths(spec Target) (skills, agents, suffix string, err error) {
	l, err := targetLayout(spec)
	return l.skills, l.agents, l.suffix, err
}
