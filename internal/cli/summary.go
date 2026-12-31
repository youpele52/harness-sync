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
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

func (o *output) changes(r syncer.Report, verbose bool) {
	type totals struct{ create, update, migrate, remove, conflict int }
	counts := map[string]*totals{}
	ids := slices.Clone(r.Targets)
	for _, op := range r.Operations {
		if state.Retired(op.Target) && !slices.Contains(ids, op.Target) {
			ids = append(ids, op.Target)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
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
		for _, id := range ids {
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
func (o *output) notes(warnings []string, verbose bool, more ...string) {
	var notes []string
	seen, commands := map[string]bool{}, map[int]string{}
	stale, skipped, translations := 0, 0, 0
	unsynced := map[string][]string{}
	reduced, unenforced := map[string][]string{}, map[string][]string{}
	for _, w := range warnings {
		w, command, _ := strings.Cut(w, syncer.CleanUp)
		if command != "" {
			// A command has to stay whole, so it is neither wrapped nor shortened.
			w += strings.TrimRight(syncer.CleanUp, " ")
		}
		if !verbose {
			id, msg, _ := strings.Cut(w, ": ")
			if agent, detail, ok := strings.Cut(strings.TrimPrefix(msg, "agent "), ": "); ok && mdsource.PolicyTargetFor(inspection.Renderer(id)) != nil {
				target := mdsource.PolicyTargetFor(inspection.Renderer(id))
				if strings.HasPrefix(detail, mdsource.AccessReduced) {
					if !slices.Contains(reduced[id], agent) {
						reduced[id] = append(reduced[id], agent)
					}
					continue
				}
				if target.LimitWarning != "" && detail == target.LimitWarning {
					if !slices.Contains(unenforced[id], agent) {
						unenforced[id] = append(unenforced[id], agent)
					}
					continue
				}
				if detail == target.PromptsWarning() {
					translations++
					continue
				}
				if id != "muse" && !strings.Contains(agent, " withheld") {
					w = id + ": " + detail
				}
			}
			if agent, ending, ok := unsyncedAgent(msg); ok {
				group := id + ": agents" + strings.Replace(ending, " is", "", 1)
				unsynced[group] = append(unsynced[group], agent)
				continue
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
			case strings.HasPrefix(w, "extension referenced in user settings;") || w == "pi: Pi extension loading and delegation are not verified":
				w = "Pi: extension loading and delegation are unverified."
			case strings.HasPrefix(w, "Pi already discovers the entire source"):
				w = "Pi already reads the source folder, including excluded skills."
			case strings.HasPrefix(w, "excluded "):
				w = "Excluded: " + strings.TrimPrefix(w, "excluded ")
			}
			if seen[w+command] {
				continue
			}
			seen[w+command] = true
			if o.home != "" {
				w = strings.ReplaceAll(w, o.home+string(os.PathSeparator), "~/")
			}
		}
		commands[len(notes)] = command
		notes = append(notes, w)
	}
	if stale > 0 {
		notes = append(notes, countLabel(stale, "stale Python record")+" preserved. Add --verbose for paths.")
	}
	if skipped > 0 {
		notes = append(notes, countLabel(skipped, "original item")+" preserved at the source.")
	}
	for _, id := range slices.Sorted(maps.Keys(reduced)) {
		notes = append(notes, id+": access reduced for "+agentList(reduced[id])+". See --verbose.")
	}
	for _, id := range slices.Sorted(maps.Keys(unenforced)) {
		notes = append(notes, id+": "+mdsource.PolicyTargetFor(inspection.Renderer(id)).LimitSummary+agentList(unenforced[id])+". See --verbose.")
	}
	for _, group := range slices.Sorted(maps.Keys(unsynced)) {
		notes = append(notes, group+": "+agentList(unsynced[group])+". See --verbose.")
	}
	notes = append(notes, more...)
	if translations > 0 {
		notes = append(notes, "Agent permissions and behavior may differ. See --verbose.")
	}
	for i, note := range notes {
		if i == 0 {
			o.section("Notes")
		}
		o.line("  %s", note)
		if command := commands[i]; command != "" {
			o.WriteString("    " + command + "\n")
		}
	}
}

// unsyncedAgent reads a warning that names one agent as left out.
func unsyncedAgent(text string) (agent, ending string, ok bool) {
	for _, ending := range []string{syncer.NotSyncedThere, syncer.NotImportedThere} {
		if name, ok := strings.CutSuffix(strings.TrimPrefix(text, "agent "), ending); ok && strings.HasPrefix(text, "agent `") {
			return name, ending, true
		}
	}
	return "", "", false
}

func agentList(names []string) string {
	names = slices.Sorted(slices.Values(names))
	text := strings.Join(names[:min(len(names), 4)], ", ")
	if more := len(names) - 4; more > 0 {
		text += " and " + countLabel(more, "more agent")
	}
	return text
}

// lostLimits names the limits that an import left out, because the user is the
// only one who can add them to the new originals.
func lostLimits(r syncer.Report, verbose bool) []string {
	if verbose || !strings.HasPrefix(r.Mode, "import") {
		return nil
	}
	var notes []string
	lost := map[string][]string{}
	for _, warning := range r.Warnings {
		id, text, _ := strings.Cut(warning, ": ")
		var field string
		if _, err := fmt.Sscanf(text, "source field %q", &field); err == nil && displayNames[id] != "" && mdsource.LimitField(field) {
			field = "`" + field + "`"
			if strings.Contains(text, mdsource.TopLevel) {
				field += " " + mdsource.TopLevel
			}
			lost[id] = append(lost[id], field)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(lost)) {
		fields := strings.Join(slices.Compact(slices.Sorted(slices.Values(lost[id]))), ", ")
		text := "Limits not carried over to " + harnessName(id) + ": " + fields + "."
		if mdsource.PolicyTargetFor(inspection.Renderer(id)) != nil {
			// Access was removed there instead, so nothing got wider.
			text = "Some limits may work differently in " + harnessName(id) + ", and access may be reduced: " + fields + "."
		}
		notes = append(notes, text+" Check the imported agents before you use them.")
	}
	return notes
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
	if len(r.Kept) > 0 {
		paths := make([]string, len(r.Kept))
		for i, p := range r.Kept {
			paths[i] = o.path(p)
		}
		limit := len(paths)
		if !verbose {
			limit = min(limit, 4)
		}
		o.list("Kept", paths, limit)
	}
	if r.Backup != "" {
		o.section("Backup")
		o.line("  %s", o.path(r.Backup))
	}
	o.notes(r.Warnings, verbose, lostLimits(r, verbose)...)
	if r.Mode == "import" && r.Status == "synced" {
		o.line("Run hs again to distribute imported items.")
	}
	return o.flush(out)
}
