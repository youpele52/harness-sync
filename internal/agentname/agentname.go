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
	museAgent := target == "muse" && kind == Agent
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
	// A temporarily invalid Muse source still claims its spelled-out name.
	// Otherwise a second valid agent can overwrite its last good copy.
	if museAgent {
		ordered = append(ordered, h.Occupied...)
	}
	slices.Sort(ordered)
	changed := map[string]string{}
	// Preserved originals claim their old name before another import can.
	for _, kept := range []bool{true, false} {
		for _, name := range ordered {
			if h.Keep[name] != kept || changed[name] != "" {
				continue
			}
			next := h.Original[name]
			switch {
			case native[name] != "" && !kept:
				next = custom(name, used, museAgent)
			case museAgent:
				// Neither an imported name nor a restored original may contain digits.
				next = spellDigits(next)
				if spelled := spellDigits(name); spelled != name && (next == "" || used[next]) {
					next = spelled
					if used[next] {
						next = custom(next, used, true)
					}
				}
			}
			if next != "" && !used[next] {
				changed[name] = next
				used[next] = true
			}
		}
	}
	if museAgent {
		for _, name := range h.Occupied {
			if !slices.Contains(sources, name) {
				delete(changed, name)
			}
		}
	}
	return changed
}

func custom(name string, used map[string]bool, spell bool) string {
	base := name + "-custom"
	next := base
	for n := 2; used[next]; n++ {
		suffix := fmt.Sprint(n)
		if spell {
			suffix = spellDigits(suffix)
		}
		next = base + "-" + suffix
	}
	return next
}

var digits = [...]string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}

func spellDigits(name string) string {
	first := strings.IndexAny(name, "0123456789")
	if first < 0 {
		return name
	}
	var out strings.Builder
	out.WriteString(name[:first])
	for i := first; i < len(name); i++ {
		c := name[i]
		if c < '0' || c > '9' {
			out.WriteByte(c)
			continue
		}
		if i > 0 && name[i-1] != '-' && (name[i-1] < '0' || name[i-1] > '9') {
			out.WriteByte('-')
		}
		out.WriteString(digits[c-'0'])
		if i+1 < len(name) && name[i+1] != '-' {
			out.WriteByte('-')
		}
	}
	return out.String()
}

// Reason explains why a source name cannot be used in the target.
func (t Table) Reason(target string, kind Kind, name string) string {
	if target == "muse" && kind == Agent && strings.ContainsAny(name, "0123456789") {
		return UnsupportedName
	}
	return t.names(target, kind)[name]
}

var customName = regexp.MustCompile(`^(.+)-custom(?:-(?:[2-9]|[1-9][0-9]+))?$`)

// Recognize Muse's collision suffixes, but never infer digits in a source name.
var museCustomName = regexp.MustCompile(`^(.+)-custom(?:-(?:` + strings.Join(digits[2:], "|") + `|(?:` +
	strings.Join(digits[1:], "|") + `)(?:-(?:` + strings.Join(digits[:], "|") + `))+))?$`)

// Source maps a renamed output back to the target's own name.
func (t Table) Source(target string, kind Kind, output string) (string, bool) {
	pattern := customName
	if target == "muse" && kind == Agent {
		pattern = museCustomName
	}
	match := pattern.FindStringSubmatch(output)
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
