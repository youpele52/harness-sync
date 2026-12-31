package cli

import (
	"strings"

	"harness-sync/internal/mdsource"
)

// Only compact known Muse diagnostics. Never interpret a warning or an agent
// name as Markdown, and keep each helper list attached to its own agent.
func (o *output) terminalWarnings(notes []string, commands map[int]string, verbose bool) {
	o.section("Warnings")
	var blocked, limited []string
	for i, note := range notes {
		if !verbose && commands[i] == "" {
			if agent, helpers, ok := museDelegation(note); ok {
				if helpers == "" {
					blocked = append(blocked, agent)
				} else {
					limited = append(limited, agent+": "+helpers)
				}
				continue
			}
		}
		o.prose("  • "+note, 4)
		if command := commands[i]; command != "" {
			o.command(command)
		}
	}
	if len(blocked)+len(limited) == 0 {
		return
	}
	o.WriteByte('\n')
	o.title(3, warning, "Muse Code · Delegation limits not enforced")
	o.prose("  Muse cannot enforce these rules through agent files, even with no tools. Your Muse settings still apply. Helpers inherit the calling agent's tool and MCP limits.", 2)
	if len(blocked) > 0 {
		o.blockLabel("Delegation ban not carried over")
		o.prose("    "+strings.Join(blocked, ", "), 4)
	}
	if len(limited) > 0 {
		o.blockLabel("Allowed helpers: guidance only")
		for _, item := range limited {
			o.prose("    • "+item, 6)
		}
	}
}

func (o *output) blockLabel(label string) {
	o.WriteByte('\n')
	o.title(4, bold, label)
}

func museDelegation(note string) (string, string, bool) {
	msg, ok := strings.CutPrefix(note, "muse: agent `")
	if !ok {
		return "", "", false
	}
	name, detail, ok := strings.Cut(msg, "`: ")
	if !ok || name == "" || strings.Contains(name, "`") {
		return "", "", false
	}
	if detail == mdsource.MuseNoDelegationWarning {
		return name, "", true
	}
	names, ok := mdsource.MuseDelegationNames(detail)
	if !ok {
		return "", "", false
	}
	helpers := strings.Split(names[1:len(names)-1], "`, `")
	for _, helper := range helpers {
		if helper == "" || strings.Contains(helper, "`") {
			return "", "", false
		}
	}
	return name, strings.Join(helpers, ", "), true
}
