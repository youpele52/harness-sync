package inspection

import (
	"os"
	"path/filepath"

	"harness-sync/internal/model"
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
	l := layout{roots: []string{root}, skills: filepath.Join(root, "skills"), agents: filepath.Join(root, model.AgentDir(spec.Name)), suffix: ".md"}
	l.warnings = []string{spec.Name + " native recognition and compatibility roots are not verified"}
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
	case "copilot":
		l.warnings = append(l.warnings, "compatible shared skill and agent roots are not inspected for duplicates or precedence")
		l.suffix = ".agent.md"
	case "grok":
		l.warnings = append(l.warnings, "Grok also reads other harnesses' skills and agents; their precedence is not checked")
	case "opencode":
		l.warnings = append(l.warnings, "OpenCode native recognition and source promotion have not been verified")
	case "antigravity":
		l.warnings = append(l.warnings, "Antigravity also reads ~/.gemini and shared skill folders; their precedence is not checked")
	case "muse":
		l.warnings = append(l.warnings, "Muse Code also reads shared skill folders; their precedence is not checked")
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
		{Target: spec.Name, Artifact: "agents", Status: "not_checked", Scope: "user", Evidence: "native agent recognition and effective permissions not checked"},
	}
	return l, nil
}

// OutputPaths shares the native user layout between inspection and sync.
func OutputPaths(spec Target) (skills, agents, suffix string, err error) {
	l, err := targetLayout(spec)
	return l.skills, l.agents, l.suffix, err
}
