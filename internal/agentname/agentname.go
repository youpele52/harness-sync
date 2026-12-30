// Package agentname keeps a harness's own agent and skill names free by
// renaming the user's items in that harness only.
package agentname

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	NativeAgent     = "native_agent"
	NativeSkill     = "native_skill"
	ReservedName    = "reserved_name"
	UnsupportedName = "unsupported_name"
	OriginalName    = "original_name"
)

// Agents and skills have separate names.
type Kind string

const (
	Agent Kind = "agent"
	Skill Kind = "skill"
)

// Table lists the names each render target keeps for itself, with a reason.
// A nil Table means the built-in one.
type Table map[string]map[Kind]map[string]string

// Recheck antigravity against `agy agents` and the skills it unpacks; this is version 1.6.5.
// Recheck grok against its user guide and `grok inspect`; this is version 2.0.25.
// Recheck muse against `skills list --json`; this is version 1.5.5. Its agents are not synced yet, so they have no names here.
// Recheck omp against task/agents.ts and discovery/helpers.ts in new versions.
var builtin = Table{
	"omp": {Agent: {
		"scout": NativeAgent, "reviewer": NativeAgent, "security-reviewer": NativeAgent,
		"task": NativeAgent, "sonic": NativeAgent, "main": ReservedName, "sub": ReservedName,
	}},
	"antigravity": {
		Agent: map[string]string{"research": NativeAgent, "browser": NativeAgent, "image-generator": NativeAgent, "self": ReservedName},
		Skill: all(NativeSkill, "agy-customizations", "antigravity-guide", "automation", "conversations", "mcp-app-development", "memory",
			"migrate-agent-settings", "migrate-workflows", "permissioned-github", "plugin", "run-workflow", "swarm", "theme", "ui-plugin-navigation"),
	},
	"muse": {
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

func (t Table) names(target string, kind Kind) map[string]string {
	if t == nil {
		t = builtin
	}
	return t[target][kind]
}

// Has reports whether a target keeps any name for itself.
func (t Table) Has(target string) bool {
	return len(t.names(target, Agent))+len(t.names(target, Skill)) > 0
}

type Hints struct {
	Keep     map[string]bool   // source names whose original already lives in this target
	Original map[string]string // imported source name -> name before an import rename
	Occupied []string          // names of skipped source definitions
	Skipped  []string          // source agents that this target does not take
}

// Assign returns only the names that change. The result depends on the set of
// sources, never on their order.
func (t Table) Assign(target string, kind Kind, sources []string, h Hints) map[string]string {
	native := t.names(target, kind)
	used := map[string]bool{}
	for _, names := range [][]string{sources, h.Occupied} {
		for _, name := range names {
			used[name] = true
		}
	}
	for name := range native {
		used[name] = true
	}
	ordered := slices.Clone(sources)
	slices.Sort(ordered)
	changed := map[string]string{}
	// Preserved originals claim their old name before another import can.
	for _, kept := range []bool{true, false} {
		for _, name := range ordered {
			if h.Keep[name] != kept || changed[name] != "" {
				continue
			}
			next := h.Original[name]
			if native[name] != "" && !kept {
				next = name + "-custom"
				for n := 2; used[next]; n++ {
					next = fmt.Sprintf("%s-custom-%d", name, n)
				}
			}
			if next != "" && !used[next] {
				changed[name] = next
				used[next] = true
			}
		}
	}
	return changed
}

// Reason explains why a source name cannot be used in the target.
func (t Table) Reason(target string, kind Kind, name string) string {
	return t.names(target, kind)[name]
}

var customName = regexp.MustCompile(`^(.+)-custom(?:-(?:[2-9]|[1-9][0-9]+))?$`)

// Source maps a renamed output back to the target's own name.
func (t Table) Source(target string, kind Kind, output string) (string, bool) {
	match := customName.FindStringSubmatch(output)
	if match == nil || t.names(target, kind)[match[1]] == "" {
		return "", false
	}
	return match[1], true
}

// Mentions is deliberately narrow because names such as task and plan are
// ordinary words.
func Mentions(kind Kind, text, name string) bool {
	n := regexp.QuoteMeta(name)
	pattern := "`" + n + "`" + `|"` + n + `"|'` + n + `'|“` + n + `”|‘` + n + `’`
	if kind == Skill {
		// A slash or dollar command, but not part of a path.
		pattern += `|(?:^|[^\w/$.~-])[/$]` + n + `(?:$|[^\w/.-]|\.(?:$|\s))|(?:^|[^\w-])` + n + `\s+(?i:skill)(?:$|[^\w-])`
	} else {
		pattern += `|(?:^|[^\w@-])@(?:agent::)?` + n + `(?:$|[^\w-])|(?:^|[^\w-])` + n + `\s+(?i:sub)?(?i:agent)(?:$|[^\w-])`
	}
	return regexp.MustCompile(pattern).MatchString(text)
}

// MentionWarning reports references in an agent that still use a changed agent
// name, except its references to itself. It returns "" when there are none.
func MentionWarning(agent string, changed map[string]string, texts ...string) string {
	return mentionWarning(Agent, "agent `"+agent+"`", agent, changed, texts)
}

// SkillMentionWarning does the same for skill names, in a skill or an agent.
func SkillMentionWarning(in Kind, item string, changed map[string]string, texts ...string) string {
	self := ""
	if in == Skill {
		self = item
	}
	return mentionWarning(Skill, string(in)+" `"+item+"`", self, changed, texts)
}

func mentionWarning(kind Kind, item, self string, changed map[string]string, texts []string) string {
	var found []string
	for name, next := range changed {
		if name != self && slices.ContainsFunc(texts, func(text string) bool { return Mentions(kind, text, name) }) {
			found = append(found, fmt.Sprintf("`%s` (now `%s`)", name, next))
		}
	}
	if len(found) == 0 {
		return ""
	}
	slices.Sort(found)
	label := ""
	if kind == Skill {
		label = "skill "
	}
	return fmt.Sprintf("%s still mentions %s%s; check its text", item, label, strings.Join(found, ", "))
}
