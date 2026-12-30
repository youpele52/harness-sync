package cli

import (
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/plan"
	"harness-sync/internal/syncer"
)

func (o *output) changes(r syncer.Report, verbose bool) {
	type totals struct{ create, update, migrate, remove, conflict int }
	counts := map[string]*totals{}
	for _, id := range r.Targets {
		counts[id] = &totals{}
	}
	for _, op := range r.Operations {
		c := counts[op.Target]
		if c == nil {
			continue
		}
		switch op.Action {
		case "create":
			c.create++
		case "update":
			c.update++
		case "migrate":
			c.migrate++
		case "remove":
			c.remove++
		}
	}
	for _, issue := range r.Conflicts {
		if c := counts[issue.Target]; c != nil {
			c.conflict++
		}
	}
	if len(r.Targets) > 0 && r.Status != "clean" && r.Status != "error" {
		title := "By destination"
		if r.Status == "conflict" || r.Status == "incomplete" || r.Status == "bootstrap_failed" || r.Status == "rolled_back" || r.Status == "recovery_required" {
			title = "Proposed changes"
		}
		o.section(title)
		for _, id := range r.Targets {
			c := counts[id]
			var parts []string
			for _, v := range []struct {
				n     int
				label string
			}{{c.create, "create"}, {c.update, "update"}, {c.migrate, "migrate"}, {c.remove, "remove"}, {c.conflict, "blocked"}} {
				if v.n > 0 {
					parts = append(parts, fmt.Sprintf("%d %s", v.n, v.label))
				}
			}
			if len(parts) == 0 {
				parts = append(parts, "No changes")
			}
			o.row(harnessName(id), strings.Join(parts, "  "))
		}
	}
	var paths []string
	for _, op := range r.Operations {
		if verbose || op.Action == "remove" || strings.HasPrefix(r.Mode, "import") || len(r.Operations) <= 5 {
			paths = append(paths, fmt.Sprintf("%s %s  %s", op.Action, op.Kind, o.path(op.Destination)))
		}
	}
	o.list("Files", paths, len(paths))
	if len(paths) < len(r.Operations) && r.Status != "synced" {
		o.line("  Add --verbose for every planned path.")
	}
	for _, group := range []struct {
		title string
		items []syncer.Rename
	}{{"Renamed agents", r.AgentRenames}, {"Renamed skills", r.SkillRenames}} {
		var renames []string
		for _, rename := range group.items {
			if verbose || rename.Reason != agentname.OriginalName && len(r.Operations)+len(r.Conflicts) > 0 {
				renames = append(renames, renameText(rename.Reason, rename.Target, rename.SourceName, rename.Name))
			}
		}
		o.list(group.title, renames, len(renames))
	}
}

func renameText(reason, target, source, name string) string {
	switch reason {
	case agentname.NativeAgent, agentname.NativeSkill:
		return fmt.Sprintf("%s has its own `%s`; yours is `%s` there.", target, source, name)
	case agentname.ReservedName:
		return fmt.Sprintf("%s reserves `%s`; yours is `%s` there.", target, source, name)
	case agentname.UnsupportedName:
		return fmt.Sprintf("%s cannot use the name `%s`; yours is `%s` there.", target, source, name)
	}
	return fmt.Sprintf("`%s` keeps its original name `%s` in %s.", source, name, target)
}

func (o *output) conflicts(items []plan.IntentConflict, verbose bool) {
	if len(items) == 0 {
		return
	}
	o.section("Conflicts")
	byReason := map[string][]string{}
	var order []string
	for _, item := range items {
		if _, ok := byReason[item.Reason]; !ok {
			order = append(order, item.Reason)
		}
		byReason[item.Reason] = append(byReason[item.Reason], o.path(item.Destination))
	}
	for _, reason := range order {
		paths := byReason[reason]
		o.line("  %s: %s", countLabel(len(paths), "path"), reason)
		limit := len(paths)
		if !verbose {
			limit = min(limit, 3)
		}
		for _, p := range paths[:limit] {
			o.line("    %s", p)
		}
		if limit < len(paths) {
			o.line("    + %d more. Add --verbose to see all conflicts.", len(paths)-limit)
		}
	}
}

// Collapse only known repetitive diagnostics. Preserve unfamiliar warnings,
// especially conflicts, bootstrap results, skipped inputs and exclusions.
func (o *output) notes(warnings []string, verbose bool) {
	var notes []string
	seen := map[string]bool{}
	stale, skipped, translations := 0, 0, 0
	reduced := map[string][]string{}
	for _, w := range warnings {
		if !verbose {
			id, msg, _ := strings.Cut(w, ": ")
			if agent, detail, ok := strings.Cut(strings.TrimPrefix(msg, "agent "), ": "); ok && mdsource.PolicyTargetFor(inspection.Renderer(id)) != nil {
				if strings.HasPrefix(detail, mdsource.AccessReduced) {
					if !slices.Contains(reduced[id], agent) {
						reduced[id] = append(reduced[id], agent)
					}
					continue
				}
				if detail == mdsource.PolicyTargetFor(inspection.Renderer(id)).PromptsWarning() {
					translations++
					continue
				}
				w = id + ": " + detail
			}
			switch {
			case strings.HasPrefix(w, "Python stale: "):
				stale++
				continue
			case strings.HasPrefix(w, "preserved original "):
				skipped++
				continue
			case displayNames[id] != "" && (msg == "native recognition and effective permissions are not verified" || strings.HasPrefix(msg, `source field "`) || strings.Contains(msg, "delegation semantics")):
				translations++
				continue
			case strings.HasPrefix(w, "skipped ") && strings.Contains(w, "configuration or ambiguous launcher alone"):
				name := strings.TrimPrefix(id, "skipped ")
				w = harnessName(name) + " skipped. Select explicitly with --target " + name + "."
			case w == inspection.OmpSettingsWarning:
				w = "omp: its settings can hide synced items."
			case strings.HasSuffix(w, mdsource.OmpURLWarning):
				w = mdsource.OmpURLWarning
			case strings.HasPrefix(w, "Cursor CLI ignores") || strings.HasPrefix(w, "cursor: Cursor CLI does not load"):
				w = "Cursor: user agents work in the editor, not the CLI."
			case strings.HasPrefix(w, "extension referenced in user settings;") || w == "pi: Pi extension loading and delegation are not verified":
				w = "Pi: extension loading and delegation are unverified."
			case strings.HasPrefix(w, "Pi already discovers the entire source"):
				w = "Pi already reads the source folder, including excluded skills."
			case strings.HasPrefix(w, "excluded "):
				w = "Excluded: " + strings.TrimPrefix(w, "excluded ")
			}
			if seen[w] {
				continue
			}
			seen[w] = true
			if o.home != "" {
				w = strings.ReplaceAll(w, o.home+string(os.PathSeparator), "~/")
			}
		}
		notes = append(notes, w)
	}
	if stale > 0 {
		notes = append(notes, countLabel(stale, "stale Python record")+" preserved. Add --verbose for paths.")
	}
	if skipped > 0 {
		notes = append(notes, countLabel(skipped, "original item")+" preserved at the source.")
	}
	for _, id := range slices.Sorted(maps.Keys(reduced)) {
		agents := slices.Sorted(slices.Values(reduced[id]))
		text := id + ": access reduced for " + strings.Join(agents[:min(len(agents), 4)], ", ")
		if more := len(agents) - 4; more > 0 {
			text += " and " + countLabel(more, "more agent")
		}
		notes = append(notes, text+". See --verbose.")
	}
	if translations > 0 {
		notes = append(notes, "Agent permissions and behavior may differ. See --verbose.")
	}
	o.list("Notes", notes, len(notes))
}

func printSummary(out io.Writer, r syncer.Report, verbose bool) error {
	o := newOutput(out)
	mode := map[string]string{"sync": "Sync", "dry-run": "Dry run", "status": "Status", "import": "Import", "import-preview": "Import preview"}[r.Mode]
	result := map[string]string{"partial": "Local conflicts skipped", "rolled_back": "Rolled back", "recovery_required": "Recovery required", "clean": "Up to date", "planned": "Preview only", "synced": "Complete", "stale": "Stale items retained", "conflict": "Blocked by conflicts", "drift": "Changes detected", "error": "Failed", "incomplete": "Incomplete", "bootstrap_failed": "Pi setup failed", "no_targets": "No targets selected"}[r.Status]
	o.line("%s   %s", mode, result)
	if r.Source != "" {
		o.line("Source: %s", harnessName(r.Source))
	}
	switch r.Status {
	case "rolled_back":
		o.line("The sync failed. Verified file changes were reversed; check the cause before retrying.")
	case "recovery_required":
		o.line("Preserve the backup and pending marker. Inspect hs rollback --recover --dry-run.")
	case "conflict":
		o.line("%s. No changes applied.", countLabel(len(r.Conflicts), "conflict"))
	case "synced", "partial", "incomplete", "bootstrap_failed":
		o.line("%d of %d changes completed.", len(r.Completed), len(r.Operations))
	case "planned", "drift":
		o.line("%s planned. No files written.", countLabel(len(r.Operations), "change"))
	case "clean":
		o.line("%s checked. No changes needed.", countLabel(len(r.Targets), "destination"))
	}
	o.list("Errors", r.Errors, len(r.Errors))
	o.changes(r, verbose)
	if r.Status == "incomplete" || r.Status == "bootstrap_failed" {
		o.list("Completed before failure", r.Completed, len(r.Completed))
	}
	o.conflicts(r.Conflicts, verbose)
	if len(r.Stale) > 0 {
		paths := make([]string, len(r.Stale))
		for i, p := range r.Stale {
			paths[i] = o.path(p)
		}
		limit := len(paths)
		if !verbose {
			limit = min(limit, 4)
		}
		o.list("Stale at preflight", paths, limit)
	}
	if r.Backup != "" {
		o.section("Backup")
		o.line("  %s", o.path(r.Backup))
	}
	o.notes(r.Warnings, verbose)
	if r.Mode == "import" && r.Status == "synced" {
		o.line("Run hs again to distribute imported items.")
	}
	return o.flush(out)
}
