package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"harness-sync/internal/prompt"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

type assistOptions struct {
	dir, id, harness                                    string
	list, last, clear, yes, copy, print, portable, json bool
}

func assistCommand(args []string, out, stderr io.Writer, ui prompt.UI) int {
	var f assistOptions
	flags := flag.NewFlagSet("assist", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		printCommandOptions(flags, "Usage: hs assist [show ID | --last | --list | --clear] [options]", []commandExample{
			{"hs assist", "Review the last failure or copy and open an empty CLI"},
			{"hs assist show ID --json", "Retrieve one sanitized local report"},
			{"hs assist --portable", "Display a self-contained summary for another host"},
		}, 26, "")
	}
	flags.BoolVar(&f.list, "list", false, "list recent diagnostic reports")
	flags.BoolVar(&f.last, "last", false, "select the most recent report (default)")
	flags.BoolVar(&f.clear, "clear", false, "clear only local diagnostic history")
	flags.BoolVar(&f.yes, "yes", false, "confirm --clear without prompting")
	flags.BoolVar(&f.copy, "copy", false, "copy the prompt without launching (terminal only)")
	flags.BoolVar(&f.print, "print", false, "display the prompt without launching")
	flags.BoolVar(&f.portable, "portable", false, "use a sanitized summary without local lookup")
	flags.BoolVar(&f.json, "json", false, "emit JSON without prompting or launching")
	flags.StringVar(&f.dir, "state-dir", "", "absolute state directory")
	flags.StringVar(&f.harness, "harness", "", "choose a troubleshooting harness for this session only")
	if len(args) > 0 && args[0] == "show" {
		if len(args) < 2 || !syncer.ValidAssistID(args[1]) {
			flags.SetOutput(plainLog{stderr})
			flags.Usage()
			return 2
		}
		f.id = args[1]
		args = args[2:]
	}
	if code, done := parseOptions(flags, args, out); done {
		return code
	}
	if err := state.RetiredError(f.harness); err != nil {
		if f.json {
			stderr = plainLog{stderr}
		}
		message(stderr, failure, err)
		return 2
	}
	selectors := 0
	for _, selected := range []bool{f.list, f.clear, f.last, f.id != ""} {
		if selected {
			selectors++
		}
	}
	if selectors > 1 || f.yes && !f.clear || f.copy && (f.print || f.json) || (f.list || f.clear) && (f.copy || f.print || f.portable || f.harness != "") || f.harness != "" && (displayNames[f.harness] == "" || f.id != "" || f.print || f.copy || f.portable || f.json) {
		flags.Usage()
		return 2
	}
	if f.json {
		ui = nil
	}
	if err := f.run(out, ui); err != nil {
		return assistError(out, stderr, f.json, err)
	}
	return 0
}

func (f assistOptions) run(out io.Writer, ui prompt.UI) error {
	dir, err := preferenceDir(f.dir)
	if err != nil {
		return err
	}
	settings, records, err := syncer.ReadAssist(dir)
	if err != nil {
		return err
	}
	if f.clear {
		if !f.yes {
			if ui == nil {
				return fmt.Errorf("use --clear --yes to explicitly clear diagnostic history")
			}
			ok, err := ui.Confirm("Clear local diagnostic reports only?")
			if err != nil {
				return err
			}
			if !ok {
				return prompt.ErrCanceled
			}
		}
		if err = syncer.ClearAssist(dir); err != nil {
			return err
		}
		if f.json {
			return json.NewEncoder(out).Encode(map[string]any{"format_version": 1, "status": "cleared", "exit_code": 0})
		}
		_, err = message(out, success, "Diagnostic history cleared. Backups and preferences were not changed.")
		return err
	}
	if f.list {
		if records == nil {
			records = []syncer.AssistRecord{}
		}
		if f.json {
			return json.NewEncoder(out).Encode(map[string]any{"format_version": 1, "reports": records, "exit_code": 0})
		}
		o := newOutput(out)
		o.heading("Diagnostic history", countLabel(len(records), "report"), info)
		history := o.historyTable("Report ID", tableColumn{"Operation", 10}, tableColumn{"Code", 12})
		for _, rec := range records {
			created := rec.Time.Format("2006-01-02 15:04 UTC")
			if o.rich {
				history.row(rec.ID, created, rec.Operation, rec.Code)
			} else {
				o.section(rec.ID)
				o.line("  %s  %s  %s", created, rec.Operation, rec.Code)
			}
		}
		return o.flush(out)
	}
	if f.id != "" {
		for len(records) > 0 && records[0].ID != f.id {
			records = records[1:]
		}
	}
	if len(records) == 0 {
		return fmt.Errorf("no matching diagnostic in this state directory; it may be expired or on another host")
	}
	a := describe(records[0])
	portable := f.portable || f.dir != "" || !canRetrieveLocal(a.ID)
	text := a.text(portable)
	if f.json {
		if f.print || f.portable {
			return json.NewEncoder(out).Encode(map[string]any{"format_version": 1, "prompt": text, "portable": portable, "exit_code": 0})
		}
		return json.NewEncoder(out).Encode(a)
	}
	if f.copy {
		if ui == nil {
			return fmt.Errorf("clipboard access requires an interactive terminal; use --print")
		}
		c := assistCapability("")
		if portable || c.Forward {
			if err := displayAssist(out, text); err != nil {
				return err
			}
			ok, err := ui.Confirm("Copy this summary using " + c.Clipboard + "?")
			if err != nil {
				return err
			}
			if !ok {
				return prompt.ErrCanceled
			}
		}
		confirmed, err := copyAssist(out, c.Copy, text)
		if !confirmed {
			_ = displayAssist(out, text)
		}
		return err
	}
	if f.print || f.portable {
		return displayAssist(out, text)
	}
	o := newOutput(out)
	if o.rich {
		o.heading("Diagnostic", "", info)
		o.copyable(codeTone, a.ID)
	} else {
		o.heading("Diagnostic", a.ID, info)
	}
	o.line("%s  %s  %s/%s", a.Version, a.Operation, a.OS, a.Arch)
	o.styled(warning, "%s (%s, exit %d)", a.Explanation, a.Effects, a.Exit)
	if a.Source != "" {
		o.line("Source: %s", harnessName(a.Source))
	}
	if len(a.Targets) > 0 {
		o.line("Targets: %s", strings.Join(a.Targets, ", "))
	}
	if o.rich {
		o.nextStep(a, f.dir, false)
	} else {
		o.line("Next: %s", a.Next)
	}
	if err = o.flush(out); err != nil {
		return err
	}
	if f.id != "" || ui == nil {
		return nil
	}
	name := f.harness
	if name == "" {
		_, name, err = assistPreference(dir, "")
		if err != nil {
			return err
		}
		if err = noteRetiredAssist(out, settings.Harness, name); err != nil {
			return err
		}
	}
	return assistMenu(out, ui, a, name, settings.Method, f.dir != "")
}
