package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"harness-sync/internal/plan"
	"harness-sync/internal/prompt"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

type rollbackResult struct {
	Assistance *assistance   `json:"assistance,omitempty"`
	Version    int           `json:"format_version"`
	Command    string        `json:"command"`
	Status     string        `json:"status"`
	Runs       []rollbackRow `json:"runs,omitempty"`
	Changes    []string      `json:"paths,omitempty"`
	Notes      []string      `json:"notes,omitempty"`
	Errors     []string      `json:"errors"`
	Exit       int           `json:"exit_code"`

	interrupted bool
}
type rollbackRow struct {
	ID          string   `json:"run_id"`
	Created     string   `json:"created"`
	Source      string   `json:"source"`
	Targets     []string `json:"targets"`
	Operations  int      `json:"operation_count"`
	Outcome     string   `json:"outcome"`
	Eligibility string   `json:"eligibility"`
	Reason      string   `json:"reason,omitempty"`
}

func (r *rollbackResult) add(run syncer.RecoveryRun) {
	rec := run.Receipt
	r.Runs = append(r.Runs, rollbackRow{rec.ID, rec.Created.Format("2006-01-02 15:04:05Z"), rec.Source, rec.Targets, len(rec.Ops), run.Outcome, run.Eligibility, run.Reason})
}

// noteRetired says when undoing these runs brings back files for a harness
// that hs no longer supports. The first run is the newest.
func (r *rollbackResult) noteRetired(runs ...syncer.RunReceipt) {
	oldest := map[string]plan.Intent{}
	for _, run := range runs {
		for _, op := range run.Ops {
			oldest[op.Destination] = op
		}
	}
	counts := map[string]int{}
	for _, op := range oldest {
		if state.Retired(op.Target) && op.Action != "create" {
			counts[op.Target]++
		}
	}
	for _, name := range state.RetiredNames() {
		if counts[name] > 0 {
			r.Notes = append(r.Notes, fmt.Sprintf("This restores %s for %s, which hs no longer supports. You can remove them again with hs --prune once it is allowed.", countLabel(counts[name], "file"), harnessName(name)))
		}
	}
}

func (r rollbackResult) print(out io.Writer, stateDir string, recover bool) error {
	o := newOutput(out)
	title, style := "Rollback", reportTone(r.Status)
	if r.Status == "rolled_back" {
		style = success
	}
	if o.rich && recover {
		title = "Recovery"
	}
	o.heading(title, strings.ReplaceAll(r.Status, "_", " "), style)
	if o.rich {
		switch r.Status {
		case "preview", "canceled":
			o.line("No changes applied.")
		case "clean":
			o.line("No changes needed.")
		}
	}
	if r.Status == "listed" && len(r.Runs) == 0 {
		o.line("No recovery receipts found.")
	}
	history := o.historyTable("Run ID", tableColumn{"Outcome", 12}, tableColumn{"Eligibility", 12})
	for _, row := range r.Runs {
		if o.rich && r.Status == "listed" {
			history.row(row.ID, row.Created, row.Outcome, row.Eligibility)
			if row.Source != "" {
				o.line("    %s → %s (%s)", harnessName(row.Source), harnessLabels(row.Targets), countLabel(row.Operations, "operation"))
			}
		} else if o.rich {
			o.WriteByte('\n')
			o.copyable(info, row.ID)
			o.row("Created", row.Created)
			o.row("Outcome", row.Outcome)
			o.row("Eligibility", row.Eligibility)
			if row.Source != "" {
				o.row("Source", harnessName(row.Source))
				o.row("Targets", harnessLabels(row.Targets))
				o.line("  %s", countLabel(row.Operations, "operation"))
			}
		} else {
			o.block(bold, row.ID)
			o.line("  %s  %s  %s", row.Created, row.Outcome, row.Eligibility)
			if row.Source != "" {
				o.line("  %s → %s (%s)", harnessName(row.Source), strings.Join(row.Targets, ", "), countLabel(row.Operations, "operation"))
			}
		}
		if row.Reason != "" && row.Eligibility != "eligible" {
			o.line("  %s", row.Reason)
		}
	}
	o.list("Affected paths", r.Changes, len(r.Changes))
	o.list("Notes", r.Notes, len(r.Notes))
	if o.rich && r.interrupted {
		o.recovery(stateDir)
	} else {
		o.list("Errors", r.Errors, len(r.Errors))
	}
	return o.flush(out)
}

func rollbackCommand(args []string, stdout, stderr io.Writer, ui prompt.UI) int {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		printOptions(fs, "Usage: hs rollback [--list | --recover | --to RUN_ID] [options]\nPreview before undoing a verified change. History is never pruned.")
	}
	list := fs.Bool("list", false, "list recent runs")
	dry := fs.Bool("dry-run", false, "preview without writing")
	recover := fs.Bool("recover", false, "review an interrupted transaction")
	to := fs.String("to", "", "restore the state after this run")
	stateDir := fs.String("state-dir", "", "absolute tool-state directory")
	machine := fs.Bool("json", false, "emit JSON")
	yes := fs.Bool("yes", false, "confirm a reviewed rollback without prompting")
	keep := fs.Int("keep-runs", 10, "number of recent runs to display (default 10)")
	if code, done := parseOptions(fs, args, stdout); done {
		return code
	}
	invalid := false
	fs.Visit(func(opt *flag.Flag) {
		if opt.Name == "keep-runs" && !*list || opt.Name == "to" && *to == "" {
			invalid = true
		}
	})
	if invalid || *keep < 1 || *keep > 10000 || *recover && *to != "" || *list && (*dry || *yes || *recover || *to != "") || *yes && *dry {
		fs.Usage()
		return 2
	}
	r := rollbackResult{Version: 1, Command: "rollback", Status: "clean", Errors: []string{}}
	authorized := false
	run := func() error {
		dir, err := preferenceDir(*stateDir)
		if err != nil {
			return err
		}
		var apply func() error
		var pending *syncer.RecoveryRun
		if !*list {
			pending, err = syncer.PendingRecovery(dir)
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		if pending != nil && !*recover {
			r.interrupted = true
			return fmt.Errorf("interrupted sync; inspect hs rollback --recover --dry-run")
		}
		if *recover {
			if pending == nil {
				return nil
			}
			r.add(*pending)
			for _, op := range pending.Receipt.Ops {
				r.Changes = append(r.Changes, op.Destination)
			}
			r.noteRetired(pending.Receipt)
			apply = func() error { return syncer.RecoverPending(dir, *pending) }
		} else {
			runs, err := syncer.ListRecovery(dir)
			if err != nil {
				return err
			}
			if *list {
				r.Status = "listed"
				for _, entry := range runs[:min(*keep, len(runs))] {
					r.add(entry)
				}
				return nil
			}
			if *to != "" {
				plan, err := syncer.PlanRollbackRange(dir, *to)
				if err != nil {
					return err
				}
				if len(plan.RunIDs) == 0 {
					return nil
				}
				var receipts []syncer.RunReceipt
				byID := map[string]syncer.RecoveryRun{}
				for _, entry := range runs {
					byID[entry.Receipt.ID] = entry
				}
				for _, id := range plan.RunIDs {
					entry := byID[id]
					entry.Eligibility = "verified range"
					entry.Reason = ""
					r.add(entry)
					receipts = append(receipts, entry.Receipt)
				}
				r.noteRetired(receipts...)
				r.Changes = plan.Destinations
				apply = func() error { return syncer.ApplyRollbackRange(dir, plan) }
			} else {
				if len(runs) == 0 {
					return nil
				}
				latest := runs[0]
				r.add(latest)
				if latest.Eligibility != "eligible" || latest.Receipt.Type == "rollback" {
					return fmt.Errorf("latest run cannot be undone: %s", latest.Reason)
				}
				for _, op := range latest.Receipt.Ops {
					r.Changes = append(r.Changes, op.Destination)
				}
				r.noteRetired(latest.Receipt)
				apply = func() error { return syncer.UndoLatest(dir, latest.Receipt.ID) }
			}
		}
		r.Status = "preview"
		if *dry {
			return nil
		}
		if !*yes {
			if *machine || ui == nil {
				return fmt.Errorf("preview with --dry-run and explicitly confirm with --yes")
			}
			if err := r.print(stdout, *stateDir, *recover); err != nil {
				return err
			}
			ok, err := ui.Confirm("Apply this recovery plan?")
			if err != nil {
				return err
			}
			if !ok {
				return prompt.ErrCanceled
			}
		}
		authorized = true
		if err = apply(); err != nil {
			return err
		}
		r.Status = "rolled_back"
		if *recover {
			r.Status = "recovered"
		}
		return nil
	}
	if err := run(); err != nil {
		if errors.Is(err, prompt.ErrCanceled) {
			r.Status = "canceled"
			r.Exit = 130
		} else {
			r.Status = "blocked"
			r.Exit = 3
			r.Errors = append(r.Errors, err.Error())
			r.Assistance = incident("rollback", "", syncer.Report{Exit: 3}, err)
			if authorized && !*list && !*dry {
				r.Assistance.save(*stateDir)
			} else {
				r.Assistance.Effects = "read_only"
			}
		}
	}
	var err error
	if *machine {
		err = json.NewEncoder(stdout).Encode(r)
	} else {
		err = r.print(stdout, *stateDir, *recover)
	}
	if err != nil {
		if *machine {
			stderr = plainLog{stderr}
		}
		message(stderr, failure, err)
		return 3
	}
	if !*machine {
		if *yes {
			ui = nil
		}
		r.Assistance.offer(stdout, ui, *stateDir, "", r.interrupted)
	}
	return r.Exit
}
