package cli

import (
	"fmt"

	"harness-sync/internal/plan"
	"harness-sync/internal/prompt"
	"harness-sync/internal/syncer"
)

func (f syncFlags) resolveConflicts() (syncer.Report, error) {
	ui := f.ui
	f.ui = nil
	f.dry = true
review:
	for {
		var p syncer.Projection
		f.projection = &p
		r, err := f.run()
		r.Mode = "sync"
		if err != nil || r.Status == "error" || r.Status == "no_targets" || r.SourceChanged {
			return r, err
		}
		if len(r.Conflicts) == 0 && len(r.Operations) == 0 {
			return r, nil
		}
		for _, c := range r.Conflicts {
			if c.Reason != "destination is unowned or ownership has drifted" && c.Reason != "stale object ownership has drifted" {
				return r, nil
			}
			for {
				o := newOutput(f.out)
				if o.rich {
					o.heading("Conflict", harnessName(c.Target), warning)
					o.line("  %s", o.path(c.Destination))
				} else {
					o.line("%s: %s", harnessName(c.Target), o.path(c.Destination))
				}
				o.line("  %s", c.Reason)
				if err := o.flush(f.out); err != nil {
					return r, err
				}
				i, err := ui.Choose("How should this conflict be handled?", []prompt.Choice{{Label: "Inspect difference"}, {Label: "Keep local and skip this run"}, {Label: "Recheck after manual correction"}, {Label: "Cancel"}}, 0)
				if err != nil {
					return r, err
				}
				switch i {
				case 0:
					item, ok := p.Desired[c.Destination]
					text := "Stale output. No replacement is planned."
					if ok {
						text = changeText(p, plan.Intent{Destination: c.Destination, Kind: item.Kind, Value: item.Value})
					}
					detail := newOutput(f.out)
					detail.diffText(text)
					if err := detail.flush(f.out); err != nil {
						return r, err
					}
					continue
				case 1:
				case 2:
					continue review
				default:
					return r, prompt.ErrCanceled
				}
				break
			}
		}
		if len(r.Operations) == 0 {
			r.Status = "partial"
			r.Exit = 3
			return r, nil
		}
		o := newOutput(f.out)
		o.title(1, bold, "Source: "+harnessName(r.Source))
		o.changes(r, true)
		o.reportNotes(r, f)
		if err := o.flush(f.out); err != nil {
			return r, err
		}
		yes, err := ui.Confirm(fmt.Sprintf("Apply %d changes and leave %d conflicts untouched?", len(r.Operations), len(r.Conflicts)))
		if err != nil {
			return r, err
		}
		if !yes {
			return r, prompt.ErrCanceled
		}
		f.dry = false
		f.reviewed = &p
		f.projection = nil
		applied, err := f.run()
		if err == nil && applied.Exit == 0 && len(r.Conflicts) > 0 {
			applied.Conflicts = r.Conflicts
			applied.Status = "partial"
			applied.Exit = 3
		}
		return applied, err
	}
}
