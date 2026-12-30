// Package inspection combines read-only target preflight across harnesses.
package inspection

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"harness-sync/internal/agentname"
	"harness-sync/internal/model"
	"harness-sync/internal/plan"
	"harness-sync/internal/portability"
	"harness-sync/internal/securefs"
)

type Target struct {
	Name       string
	Root       string
	SkillsRoot string
}

// SkillNaming maps source skill names to their names in one target.
type SkillNaming struct {
	Names    map[string]string
	Warnings []string
}

// Request is a restricted point-in-time inspection, never authorization.
type Request struct {
	Source                   string
	Roots                    []string
	Skills                   string
	State                    string
	Agents                   []string
	Issues                   []model.Issue
	Unsynced                 []model.Issue // agents that hs cannot sync from this source yet
	Managed                  []string      // paths in the source that hs recorded as its own output
	Linked                   []string      // other links and generated files there, which hs skips too
	Portability              portability.Portability
	Rendered                 []model.RenderedTarget
	Targets                  []Target
	Names                    agentname.Table        // nil uses the built-in names
	SkillNames               map[string]SkillNaming // by render target, only where a skill is renamed
	PreparePi, Prune, Status bool
}

// Inspect opens one manifest snapshot and checks overlap across every target.
func Inspect(req Request) (*plan.TargetInspection, error) {
	sourceRoots, sourceSkills, statePath := req.Roots, req.Skills, req.State
	sourceAgents, issues, portability, rendered, specs := req.Agents, req.Issues, req.Portability, req.Rendered, req.Targets
	preparePi, prune, skipUnrequested := req.PreparePi, req.Prune && !req.Status, req.Source != "opencode" || len(issues) > 0
	if Renderer(req.Source) == "" {
		return nil, fmt.Errorf("unknown source %q", req.Source)
	}
	for _, spec := range specs {
		if spec.Name == req.Source {
			return nil, fmt.Errorf("source cannot target itself")
		}
	}
	if err := CheckSharedRoots(req.Source, sourceRoots, specs); err != nil {
		return nil, err
	}
	if len(sourceRoots) == 0 || !filepath.IsAbs(sourceSkills) || filepath.Clean(sourceSkills) != sourceSkills || !filepath.IsAbs(statePath) || filepath.Clean(statePath) != statePath || len(specs) == 0 {
		return nil, fmt.Errorf("absolute source/state roots and at least one target are required")
	}
	if prune && skipUnrequested {
		if req.Source == "opencode" {
			return nil, fmt.Errorf("prune unavailable while source definitions are skipped")
		}
		if specs[0].Name == "opencode" && len(specs) == 1 {
			return nil, fmt.Errorf("cannot inspect prune while source promotion is not established")
		}
		return nil, fmt.Errorf("prune is unavailable while source promotion is unverified")
	}
	covered := false
	for _, root := range sourceRoots {
		if !filepath.IsAbs(root) || filepath.Clean(root) != root {
			return nil, fmt.Errorf("source roots must be clean and absolute")
		}
		relative, err := filepath.Rel(root, sourceSkills)
		if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			covered = true
		}
	}
	if !covered {
		return nil, fmt.Errorf("skill source is outside declared source roots")
	}
	snapshot, err := plan.SnapshotSkills(sourceSkills, portability.Shared)
	if err != nil {
		return nil, fmt.Errorf("inspect supporting skill assets: %w", err)
	}
	byRenderer := map[string][]model.RenderedAgent{}
	for _, item := range rendered {
		if _, exists := byRenderer[item.Target]; exists {
			return nil, fmt.Errorf("duplicate rendered target %q", item.Target)
		}
		byRenderer[item.Target] = item.Agents
	}
	ordered := append([]Target{}, specs...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].Name < ordered[j].Name })
	var roots []*os.Root
	defer func() {
		for _, root := range roots {
			root.Close()
		}
	}()
	var scopes []plan.TargetOutputScope
	var desired []plan.DesiredOutput
	var protected []plan.ProtectedOutput
	var capabilities []plan.TargetCapability
	var warnings []string
	var piRoot *os.Root
	var piAgents []plan.AgentCandidate
	var copilotRoot *os.Root
	var copilotAgents []model.RenderedAgent
	for i, spec := range ordered {
		if i > 0 && ordered[i-1].Name == spec.Name {
			return nil, fmt.Errorf("duplicate target %q", spec.Name)
		}
		if !filepath.IsAbs(spec.Root) || (spec.SkillsRoot != "" && !filepath.IsAbs(spec.SkillsRoot)) {
			return nil, fmt.Errorf("target roots must be absolute")
		}
		if spec.Name != "codex" && spec.SkillsRoot != "" {
			return nil, fmt.Errorf("separate skill-root override is only supported for Codex")
		}
		renderer := Renderer(spec.Name)
		profiles, ok := byRenderer[renderer]
		if renderer == "" || (!ok && (spec.Name != "pi" || preparePi)) {
			return nil, fmt.Errorf("target %q has no rendering", spec.Name)
		}
		candidates := make([]plan.AgentCandidate, 0, len(profiles))
		for _, agent := range profiles {
			candidates = append(candidates, plan.AgentCandidate{Name: agent.Name, Content: []byte(agent.Content)})
		}
		if spec.Name == "pi" {
			if !preparePi && len(profiles) > 0 {
				return nil, fmt.Errorf("Pi agent preparation was not requested")
			}
			piRoot, err = securefs.OpenRoot(filepath.Clean(spec.Root))
			if err != nil {
				return nil, fmt.Errorf("Pi target root: %w", err)
			}
			defer piRoot.Close()
			piAgents = candidates
			continue
		}
		layout, err := targetLayout(spec)
		if err != nil {
			return nil, err
		}
		for _, dir := range layout.roots {
			root, err := securefs.OpenRoot(dir)
			if err != nil {
				return nil, fmt.Errorf("%s target root: %w", spec.Name, err)
			}
			roots = append(roots, root)
			if spec.Name == "copilot" {
				copilotRoot, copilotAgents = root, profiles
			}
		}
		skillPath, agentPath, suffix := layout.skills, layout.agents, layout.suffix
		skillIntents, err := plan.SkillLinkIntents(sourceSkills, skillPath, portability.Shared)
		if err != nil {
			return nil, err
		}
		desired = append(desired, skillIntents...)
		skipped := protectedSkills(skillPath, portability.Excluded)
		for i := range skipped {
			skipped[i].Target = spec.Name
		}
		protected = append(protected, skipped...)
		files, err := plan.AgentFileIntents(agentPath, suffix, candidates)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			desired = append(desired, file.Desired)
		}
		scopes = append(scopes, plan.TargetOutputScope{Target: spec.Name, Root: skillPath, Artifact: "skill", SkipStale: skipUnrequested}, plan.TargetOutputScope{Target: spec.Name, Root: agentPath, Artifact: "agent", Suffix: suffix, SkipStale: skipUnrequested})
		capabilities = append(capabilities, layout.capabilities...)
		warnings = append(warnings, layout.warnings...)
	}
	var inspection plan.TargetInspection
	if piRoot == nil {
		inspection, err = inspectTargetRoots(statePath, roots, sourceRoots, desired, protected, scopes, prune)
	} else {
		stateRoot, openErr := securefs.OpenRoot(statePath)
		if openErr != nil && !os.IsNotExist(openErr) {
			return nil, fmt.Errorf("state root: %w", openErr)
		}
		if stateRoot != nil {
			defer stateRoot.Close()
		}
		excluded := make([]string, 0, len(portability.Excluded))
		for _, skill := range portability.Excluded {
			excluded = append(excluded, skill.Name)
		}
		forceFiltered := false
		for _, issue := range issues {
			if strings.HasPrefix(issue.Path, "skills/") {
				forceFiltered = true
			}
		}
		inspection, err = plan.InspectPiTarget(plan.PiTargetInput{StatePath: statePath, StateRoot: stateRoot, PiRoot: piRoot, SourceRoot: sourceRoots[0], SourceRoots: sourceRoots[1:], SourceSkills: sourceSkills, SkipUnrequested: skipUnrequested, ForceFiltered: forceFiltered, PortableSkills: portability.Shared, ExcludedSkills: excluded, SourceAgents: sourceAgents, PreparedAgents: piAgents, PrepareAgents: preparePi, OtherRoots: roots, OtherDesired: desired, OtherProtected: protected, OtherScopes: scopes, Prune: prune})
	}
	if err != nil {
		return nil, err
	}
	for i := range inspection.Capabilities {
		if inspection.Capabilities[i].Target == "" {
			inspection.Capabilities[i].Target = "pi"
		}
	}
	inspection.Target = "multiple"
	if len(specs) == 1 {
		inspection.Target = specs[0].Name
	}
	if req.Status && req.Prune {
		inspection.PruneRequested = true
		inspection.Warnings = append(inspection.Warnings, "--prune is ignored with --status")
	}
	if req.Source != "opencode" {
		inspection.Warnings = append(inspection.Warnings, "source skill portability is heuristic and native semantics are not verified")
	}
	inspection.Capabilities = append(capabilities, inspection.Capabilities...)
	for _, spec := range ordered {
		for _, issue := range issues {
			artifact := "source-definition"
			if strings.HasPrefix(issue.Path, "skills/") {
				artifact = "source-skill"
			}
			if req.Source == "opencode" || strings.HasPrefix(issue.Path, "agents/") || strings.Contains(issue.Path, "#agent.") || strings.Contains(issue.Path, "#agents.") || strings.Contains(issue.Path, "#mode.") {
				artifact = "source-agent"
			}
			inspection.Skipped = append(inspection.Skipped, plan.TargetSkipped{Target: spec.Name, Artifact: artifact, Name: issue.Path, Reason: issue.Reason})
		}
		for _, agent := range req.Unsynced {
			inspection.Skipped = append(inspection.Skipped, plan.TargetSkipped{Target: spec.Name, Artifact: "source-agent", Name: agent.Path, Reason: agent.Reason})
		}
	}
	if req.Source == "opencode" && skipUnrequested {
		inspection.Warnings = append(inspection.Warnings, "unrequested ownership records are preserved because source agent definitions were skipped")
	} else if skipUnrequested {
		inspection.Warnings = append(inspection.Warnings, "source promotion is not established; unrequested ownership records are preserved")
	}
	inspection.Warnings = append(inspection.Warnings, warnings...)
	inspection.Warnings = append(inspection.Warnings, "unrelated target content and compatibility-root precedence are not fully inspected")
	if len(req.SkillNames) > 0 {
		inspection.Warnings = append(inspection.Warnings, "renamed skills are shown under their source names; use hs --dry-run for the exact outputs")
	}
	if copilotRoot != nil {
		if err := inspectCopilotAliases(copilotRoot, copilotAgents, &inspection); err != nil {
			return nil, err
		}
	}
	if err := attachTransition(&inspection, req); err != nil {
		return nil, err
	}
	inspection.SkillSnapshot = snapshot
	inspection.PublicationBlockers = publicationBlockers(&inspection)
	normalizeTargetReport(&inspection)
	return &inspection, nil
}

func Renderer(target string) string {
	switch target {
	case "claude-code":
		return "claude"
	case "opencode", "codex", "pi", "grok", "antigravity", "muse", "copilot", "devin-local", "omp":
		return target
	default:
		return ""
	}
}
