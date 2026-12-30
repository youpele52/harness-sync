// Package agentname keeps a harness's own agent names free by renaming the
// user's agents in that harness only.
package agentname

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const (
	NativeAgent  = "native_agent"
	ReservedName = "reserved_name"
	OriginalName = "original_name"
)

// Recheck these against task/agents.ts and discovery/helpers.ts in new omp versions.
var taken = map[string]map[string]string{
	"omp": {
		"scout": NativeAgent, "reviewer": NativeAgent, "security-reviewer": NativeAgent,
		"task": NativeAgent, "sonic": NativeAgent, "main": ReservedName, "sub": ReservedName,
	},
}

type Hints struct {
	Keep     map[string]bool   // source names whose original already lives in this target
	Original map[string]string // imported source name -> name before an import rename
	Occupied []string          // names of skipped source definitions
}

// Assign returns only the names that change. The result depends on the set of
// sources, never on their order.
func Assign(target string, sources []string, h Hints) map[string]string {
	native := taken[target]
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
func Reason(target, name string) string { return taken[target][name] }

var customName = regexp.MustCompile(`^(.+)-custom(?:-(?:[2-9]|[1-9][0-9]+))?$`)

// Source maps a renamed output back to the target's own agent name.
func Source(target, output string) (string, bool) {
	match := customName.FindStringSubmatch(output)
	if match == nil || taken[target][match[1]] == "" {
		return "", false
	}
	return match[1], true
}

// Mentions is deliberately narrow because names such as task and main are
// ordinary words.
func Mentions(text, name string) bool {
	n := regexp.QuoteMeta(name)
	pattern := `(?:^|[^\w@-])@(?:agent::)?` + n + `(?:$|[^\w-])` +
		"|`" + n + "`" + `|"` + n + `"|'` + n + `'|“` + n + `”|‘` + n + `’` +
		`|(?:^|[^\w-])` + n + `\s+(?i:sub)?(?i:agent)(?:$|[^\w-])`
	return regexp.MustCompile(pattern).MatchString(text)
}

// MentionWarning reports references that still use a changed name, except the
// agent's references to itself. It returns "" when there are none.
func MentionWarning(agent string, changed map[string]string, texts ...string) string {
	var found []string
	for name, next := range changed {
		if name != agent && slices.ContainsFunc(texts, func(text string) bool { return Mentions(text, name) }) {
			found = append(found, fmt.Sprintf("`%s` (now `%s`)", name, next))
		}
	}
	if len(found) == 0 {
		return ""
	}
	slices.Sort(found)
	return fmt.Sprintf("agent `%s` still mentions %s; check its text", agent, strings.Join(found, ", "))
}
