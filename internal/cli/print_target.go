package cli

import "harness-sync/internal/plan"

// Keep verbose human diagnostics separate from the machine report. The latter
// also carries raw identities, digests and complete rendered definitions.
func (o *output) inspectionDetails(p *plan.TargetInspection) {
	if t := p.SourceTransition; t != nil {
		o.section("Source transition")
		o.line("  %s: %s", t.State, t.Reason)
	}
	if len(p.Capabilities) > 0 {
		o.section("Capabilities")
		capabilities := o.table(tableColumn{"Harness", 18}, tableColumn{"Artifact", 10}, tableColumn{"Status", 14})
		for _, cap := range p.Capabilities {
			target := cap.Target
			if target == "" {
				target = p.Target
			}
			if o.rich {
				capabilities.row(harnessName(target), cap.Artifact, cap.Status)
			} else {
				o.line("  %s %s: %s", harnessName(target), cap.Artifact, cap.Status)
			}
			o.line("    %s", cap.Evidence)
		}
	}
	if len(p.PublicationBlockers) > 0 {
		o.section("Experimental publication limits")
		for _, b := range p.PublicationBlockers {
			o.line("  %s %s: %s", b.Action, b.Kind, b.Reason)
		}
	}
	if v := p.PiFilteredView; v != nil {
		o.section("Pi filtered view")
		o.line("  %s", o.path(v.Path))
		o.line("  %s", v.Warning)
	}
	if s := p.PiSettings; s != nil {
		o.section("Pi settings")
		o.line("  %s: %s", s.Action, o.path(s.Path))
		o.line("  %s", s.Reason)
	}
	if len(p.Skipped) > 0 {
		o.section("Skipped")
		for _, s := range p.Skipped {
			o.line("  %s %s: %s", harnessName(s.Target), s.Name, s.Reason)
		}
	}
	o.section("File inspection")
	for _, d := range p.Directories {
		o.line("  Create directory: %s", o.path(d.Destination))
	}
	files := o.fileTable()
	for _, op := range p.Intents.Operations {
		if o.rich {
			files.row(op.Action, op.Kind, o.path(op.Destination))
		} else {
			o.line("  %s %s: %s", op.Action, op.Kind, o.path(op.Destination))
		}
	}
	for _, item := range p.RecordMatches {
		o.line("  Record match: %s", o.path(item.Path))
	}
	for _, item := range p.StaleRecords {
		o.line("  Stale: %s", o.path(item.Path))
	}
	o.notes(p.Warnings, true)
	o.line("  Use --report for identities, hashes and rendered definitions.")
}
