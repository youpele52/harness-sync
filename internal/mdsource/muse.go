package mdsource

import (
	"encoding/json"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"
)

var museTarget = PolicyTarget{
	Name: "Muse Code", Lacks: []string{"todo", "ask"}, AdvisoryDelegation: true,
	Delegation: "When delegating, use only these agents: ",
	prepare:    prepareMuse, Frontmatter: museFrontmatter,
}

const (
	museHelpers             = " Your Muse settings still apply. Helpers inherit this agent's tool and MCP limits."
	MuseNoDelegationWarning = "Muse Code cannot disable delegation through the agent file, even with no tools." + museHelpers
	museLimitPrefix         = "Muse Code cannot limit delegation to "
	museLimitSuffix         = " through the agent file." + museHelpers
)

// MuseDelegationNames recognizes only the generated named-delegation warning.
func MuseDelegationNames(detail string) (string, bool) {
	names, ok := strings.CutPrefix(detail, museLimitPrefix)
	if !ok {
		return "", false
	}
	names, ok = strings.CutSuffix(names, museLimitSuffix)
	return names, ok && len(names) > 2 && names[0] == '`' && names[len(names)-1] == '`'
}

func prepareMuse(description string, p *Policy) string {
	const maxBytes = 4096
	if len(description) > maxBytes {
		end := maxBytes
		for !utf8.RuneStart(description[end]) {
			end--
		}
		description = description[:end]
		p.Warn("description shortened to fit Muse Code's 4,096-byte limit")
	}
	if p.Limited() {
		if !p.NoMCP {
			p.Reduce("Muse Code's tool list leaves this agent without MCP tools")
		}
		grep, glob := slices.Contains(p.Tools, "grep"), slices.Contains(p.Tools, "glob")
		if p.Restricted && grep != glob {
			if grep {
				p.Reduce("Muse Code cannot match `grep` without also allowing filename search")
			} else {
				p.Reduce("Muse Code cannot match `glob` without also allowing content search")
			}
		}
		switch {
		case len(p.Spawns) > 0:
			p.Warn(museLimitPrefix + QuoteNames(p.Spawns) + museLimitSuffix)
		case p.Restricted && !slices.Contains(p.Tools, "task"):
			p.Warn(MuseNoDelegationWarning)
		}
	}
	return description
}

// Only names accepted in agent files belong here. Muse rejects runtime tools
// (including subagent_spawn) in both lists, even though agents can use them.
func museTools(os string) []struct{ tool, name string } {
	shell := "bash"
	if os == "windows" {
		shell = "powershell"
	}
	return []struct{ tool, name string }{
		{"read", "read_file"}, {"grep", "search"}, {"bash", shell}, {"bash", shell + "_input"},
		{"edit", "edit_file"}, {"write", "write_file"}, {"web_search", "web_search"},
	}
}

func museFrontmatter(name, description string, p Policy) string {
	quote := func(value string) string { data, _ := json.Marshal(value); return string(data) }
	front := "---\nname: " + quote(name) + "\ndescription: " + quote(description) + "\n"
	if p.Limited() {
		var allowed, denied []string
		add := func(name string, allow bool) {
			if allow {
				allowed = append(allowed, name)
			} else {
				denied = append(denied, name)
			}
		}
		for _, entry := range museTools(runtime.GOOS) {
			allowed := !p.Restricted || slices.Contains(p.Tools, entry.tool)
			if p.Restricted && entry.name == "search" {
				allowed = allowed && slices.Contains(p.Tools, "glob")
			}
			add(entry.name, allowed)
		}
		// A neutral tool list never grants web fetching, even with read or
		// web search. An MCP-only limit leaves all direct tools available.
		add("web_fetch", !p.Restricted && !p.FetchDenied)
		front += "tools: [" + strings.Join(allowed, ", ") + "]\ndisallowedTools: [" + strings.Join(denied, ", ") + "]\n"
	}
	return front + "---\n"
}
