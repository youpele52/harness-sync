package cli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"harness-sync/internal/securefs"
	"harness-sync/internal/skillcopy"
)

func reportSkillStatus(regs skillRegistrationFile, bundle string, opts *skillOptions, result skillResult, out, stderr io.Writer) int {
	registered := map[string]bool{}
	for _, entry := range regs.Entries {
		if opts.target != "" && !containsString(entry.Consumers, opts.target) {
			continue
		}
		registered[entry.Path] = true
		actual, err := skillcopy.Digest(entry.Path)
		item := skillItem{Path: entry.Path, Target: strings.Join(entry.Consumers, ","), Status: "current"}
		switch {
		case err != nil:
			item.Status, item.Reason = "missing-or-unsafe", err.Error()
		case actual != entry.Digest:
			item.Status, item.Reason = "modified", "local edits preserved"
		default:
			rootIdentity, rootErr := skillObjectIdentity(filepath.Dir(entry.Path))
			objectIdentity, objectErr := skillObjectIdentity(entry.Path)
			if rootErr != nil || entry.RootIdentity != "" && !securefs.SameObject(entry.RootIdentity, rootIdentity) {
				item.Status, item.Reason = "moved", "registered root identity changed"
			} else if objectErr != nil || entry.Identity != "" && !securefs.SameObject(entry.Identity, objectIdentity) {
				item.Status, item.Reason = "replaced", "registered object identity changed"
			} else if entry.Bundle != bundle {
				item.Status = "outdated"
			}
		}
		result.Items = append(result.Items, item)
	}
	if targets, err := skillTargets(&skillOptions{all: opts.target == "", target: opts.target}); err == nil {
		for _, target := range targets {
			path := filepath.Join(target.root, "harness-sync")
			if !registered[path] {
				if _, err := os.Lstat(path); err == nil {
					result.Items = append(result.Items, skillItem{Target: target.name, Path: path, Status: "foreign", Reason: "not registered; preserved"})
				}
			}
		}
	}
	return emitSkillResult(result, "Read-only", opts.machine, out, stderr)
}

func emitSkillResult(result skillResult, phase string, machine bool, out, stderr io.Writer) int {
	if machine {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			return skillFail(plainLog{stderr}, err)
		}
		return 0
	}
	o := newOutput(out)
	o.skillReport(result, phase)
	if err := o.flush(out); err != nil {
		return skillFail(stderr, err)
	}
	return 0
}

func (o *output) skillReport(result skillResult, phase string) {
	if o.rich {
		o.heading("Operating skill "+result.Command, phase, info)
		o.row("Version", result.Version)
	} else {
		o.line("Operating skill   %s", result.Version)
	}
	items := o.table(tableColumn{"Harness", 18}, tableColumn{"Status", 14}, tableColumn{"Skill path", 16})
	for _, item := range result.Items {
		if o.rich {
			style := info
			if item.Status != "current" && !hasSkillItemMutation(item.Status) {
				style = warning
			}
			items.styledRow(1, style, harnessName(item.Target), item.Status, o.path(item.Path))
		} else {
			o.row(harnessName(item.Target), item.Status+"  "+o.path(item.Path))
		}
		if item.Reason != "" {
			o.line("    %s", item.Reason)
		}
	}
	if len(result.Items) == 0 {
		o.line("No skill registrations.")
	}
}

func skillFail(out io.Writer, err error) int { message(out, failure, err); return 3 }
