package cli

import (
	"fmt"
	"io"
	"strings"

	"harness-sync/internal/mdsource"
)

func (o *output) inventoryHeading(r preview, inv mdsource.Inventory) {
	title := harnessName(r.Source) + " inventory"
	counts := fmt.Sprintf("%s, %d portable  ·  %s", countLabel(len(inv.Skills), "skill"), len(r.Portability.Shared), countLabel(len(inv.Agents), "agent"))
	if o.rich {
		o.heading(title, counts, info)
	} else {
		o.line("%s", title)
	}
	o.line("  %s", o.path(r.Root))
	if !o.rich {
		o.line("  %s", counts)
	}
}

func printInventory(out io.Writer, r preview, verbose bool) error {
	o := newOutput(out)
	var inv mdsource.Inventory
	switch {
	case r.Canonical != nil:
		inv.Skills, inv.Agents, inv.Issues = r.Canonical.Skills, r.Canonical.Agents, r.Canonical.Skipped
	case r.Claude != nil:
		inv = *r.Claude
	case r.NativeSource != nil:
		inv = r.NativeSource.Inventory
	case r.CodexSource != nil:
		inv = r.CodexSource.Inventory
	case r.PiSource != nil:
		inv = r.PiSource.Inventory
	}
	o.inventoryHeading(r, inv)
	if len(inv.Skills) > 0 {
		o.section("Skills")
		o.line("  %s", strings.Join(inv.Skills, ", "))
	}
	if len(inv.Agents) > 0 {
		o.section("Agents")
		o.line("  %s", strings.Join(inv.Agents, ", "))
	}
	var skipped []string
	for _, issue := range inv.Issues {
		skipped = append(skipped, issue.Path+": "+issue.Reason)
	}
	for _, item := range r.Portability.Excluded {
		skipped = append(skipped, item.Name+": "+item.Reason)
	}
	if verbose {
		o.list("Skipped or excluded", skipped, len(skipped))
		o.list("Source notes", r.SourceWarnings, len(r.SourceWarnings))
		o.list("Adapter notes", inv.Warnings, len(inv.Warnings))
	} else {
		o.list("Skipped or excluded", skipped, 4)
	}
	if p := r.TargetInspection; p != nil {
		o.section("Restricted inspection: " + harnessName(p.Target))
		style := info
		if r.Status == "conflict" || r.Status == "error" {
			style = failure
		} else if r.Status == "drift" {
			style = warning
		}
		o.styled(style, "  %s · %s · %s", r.Status, countLabel(len(p.Intents.Operations), "operation"), countLabel(len(p.Intents.Stale), "stale item"))
		o.conflicts(p.Intents.Conflicts, verbose)
		if len(p.Skipped) > 0 {
			o.styled(warning, "  %s skipped", countLabel(len(p.Skipped), "item"))
		}
		if p.PiAgents != nil {
			o.line("  Pi agents: %s", p.PiAgents.Status)
		}
		if verbose {
			o.inspectionDetails(p)
		}
		o.line("  Not an apply plan. Use --dry-run without --inspect-target to preview sync.")
	}
	if p := r.PiPreview; p != nil {
		o.section("Pi preview (read-only)")
		o.row("Agent definitions", p.Agents.Status)
		o.row("Settings", p.Settings.Action)
		o.line("  Pi setup guidance: extension installation is separately opt-in.")
		if verbose {
			o.line("  %s", p.Agents.Reason)
			o.line("  %s", p.Settings.Reason)
			o.styled(warning, "  %s", p.Warning)
			o.list("Setup", p.Agents.SetupGuidance, len(p.Agents.SetupGuidance))
		}
	}
	if r.PiSource != nil {
		o.line("Pi extension: %s", r.PiSource.Extension.Message)
	}
	if len(r.Portability.Warnings) > 0 {
		o.notes(r.Portability.Warnings, verbose)
	}
	if !verbose {
		o.line("")
		o.line("Add --verbose for details or --report for JSON.")
	}
	if err := o.flush(out); err != nil {
		return err
	}
	// Only an explicit render request should dump prompt bodies to the terminal.
	if r.TargetInspection == nil && r.RenderTarget != "" {
		return printRendered(out, r)
	}
	return nil
}
