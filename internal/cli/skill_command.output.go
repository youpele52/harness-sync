package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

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
			if rootErr != nil || entry.RootIdentity != "" && rootIdentity != entry.RootIdentity {
				item.Status, item.Reason = "moved", "registered root identity changed"
			} else if objectErr != nil || entry.Identity != "" && objectIdentity != entry.Identity {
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
	return emitSkillResult(result, opts.machine, out, stderr)
}

func emitSkillResult(result skillResult, machine bool, out, stderr io.Writer) int {
	if machine {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			return skillFail(stderr, err)
		}
		return 0
	}
	o := newOutput(out)
	o.line("Operating skill   %s", result.Version)
	for _, item := range result.Items {
		o.row(harnessName(item.Target), item.Status+"  "+o.path(item.Path))
		if item.Reason != "" {
			o.line("    %s", item.Reason)
		}
	}
	if len(result.Items) == 0 {
		o.line("No skill registrations.")
	}
	if err := o.flush(out); err != nil {
		return skillFail(stderr, err)
	}
	return 0
}

func skillFail(out io.Writer, err error) int { fmt.Fprintln(out, err); return 3 }

func skillFailJSON(out io.Writer, err error, machine bool) int {
	if machine {
		_ = json.NewEncoder(out).Encode(struct {
			Error string `json:"error"`
		}{Error: err.Error()})
		return 3
	}
	return skillFail(out, err)
}
