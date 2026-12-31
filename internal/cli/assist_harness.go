package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"harness-sync/internal/prompt"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

type harnessReport struct {
	Version   int    `json:"format_version"`
	Command   string `json:"command"`
	Source    string `json:"source"`
	Harness   string `json:"harness"`
	Follows   bool   `json:"follows_source"`
	Method    string `json:"method"`
	History   bool   `json:"history_enabled"`
	Available string `json:"available"`
	Note      string `json:"note,omitempty"`
	Exit      int    `json:"exit_code"`
}

func assistError(out, stderr io.Writer, machine bool, err error) int {
	code := 3
	if errors.Is(err, prompt.ErrCanceled) {
		code = 130
	}
	if machine {
		_ = json.NewEncoder(out).Encode(map[string]any{"format_version": 1, "exit_code": code, "error": err.Error()})
	} else {
		o := newOutput(stderr)
		if o.rich && code != 130 {
			o.styled(failure, "ERROR: Assistance: %s", err)
		} else {
			o.line("Assistance: %s", err)
		}
		_ = o.flush(stderr)
	}
	return code
}

func harnessCommand(args []string, out, stderr io.Writer, ui prompt.UI) int {
	fs := flag.NewFlagSet("harness", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		printOptions(fs, "Usage: hs harness show | set [HARNESS] | reset [options]\nSet only the assistance preference. Reset follows the saved source.")
	}
	machine := fs.Bool("json", false, "emit JSON")
	explicit := fs.String("state-dir", "", "absolute state directory")
	method := fs.String("method", "", "auto, prefill, copy-launch, copy or display")
	history := fs.String("history", "", "on or off; off does not clear existing history")
	action := "show"
	selected := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		action, args = args[0], args[1:]
	}
	if action == "set" && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		selected, args = args[0], args[1:]
	}
	if code, done := parseOptions(fs, args, out); done {
		return code
	}
	if action != "set" && (action != "show" && action != "reset" || *method != "" || *history != "") || *history != "" && *history != "on" && *history != "off" {
		fs.Usage()
		return 2
	}
	switch *method {
	case "", "auto", "display", "copy", "copy-launch", "prefill":
	default:
		fs.Usage()
		return 2
	}
	fail := func(err error) int { return assistError(out, stderr, *machine, err) }
	dir, err := preferenceDir(*explicit)
	if err != nil {
		return fail(err)
	}
	prefs, _, err := syncer.ReadAssist(dir)
	if err != nil {
		return fail(err)
	}
	source, err := state.ReadPreference(dir)
	if err != nil {
		return fail(err)
	}
	if action == "reset" {
		prefs.Harness = ""
	}
	if action == "set" {
		if selected == "" && *history == "" && *method == "" {
			if *machine || ui == nil {
				return fail(fmt.Errorf("specify an assistance harness"))
			}
			initial := prefs.Harness
			if initial == "" || state.Retired(initial) {
				initial = activeSource(source)
			}
			selected, err = chooseAssistant(ui, initial)
			if err != nil {
				return fail(err)
			}
		}
		if err := state.RetiredError(selected); err != nil {
			return fail(err)
		}
		if selected != "" {
			if displayNames[selected] == "" {
				return fail(fmt.Errorf("unsupported assistance harness"))
			}
			prefs.Harness = selected
		}
		if *method != "" {
			prefs.Method = *method
			if *method == "auto" {
				prefs.Method = ""
			}
		}
		if *history != "" {
			prefs.HistoryDisabled = *history == "off"
		}
	}
	saved := prefs.Harness
	if state.Retired(saved) {
		prefs.Harness = ""
	}
	if action != "show" {
		if err = syncer.ConfigureAssist(dir, prefs); err != nil {
			return fail(err)
		}
	}
	r := harnessReport{Version: 1, Command: "harness", Source: source.Source, Harness: prefs.Harness, Follows: prefs.Harness == "", Method: prefs.Method, History: !prefs.HistoryDisabled}
	if r.Follows {
		r.Harness = activeSource(source)
	}
	if action == "show" {
		r.Note = retiredAssistNote(saved, r.Harness)
	}
	if r.Method == "" {
		r.Method = "auto"
	}
	r.Available = assistMethod(assistCapability(r.Harness))
	if *machine {
		err = json.NewEncoder(out).Encode(r)
	} else {
		o := newOutput(out)
		o.title(1, bold, "Harness preferences")
		label := harnessName(r.Harness)
		if label == "" {
			label = "Not configured"
		}
		if r.Follows {
			label += " (follows source)"
		}
		o.row("Assistance harness", label)
		o.row("Preferred method", r.Method)
		o.row("Available", r.Available)
		historyLabel := "Off"
		if r.History {
			historyLabel = "On (10 reports / 7 days)"
		}
		o.row("Diagnostic history", historyLabel)
		if r.Note != "" {
			o.styled(warning, "%s", r.Note)
		}
		err = o.flush(out)
	}
	if err != nil {
		return 3
	}
	return 0
}
