package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"harness-sync/internal/model"
	"harness-sync/internal/prompt"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

func preferenceDir(explicit string) (string, error) {
	if explicit != "" {
		if !filepath.IsAbs(explicit) {
			return "", fmt.Errorf("state directory must be absolute")
		}
		return filepath.Clean(explicit), nil
	}
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(config, "harness-sync"), nil
}

// activeSource is empty when the saved default can no longer be used.
func activeSource(pref state.Preference) string {
	if state.Retired(pref.Source) {
		return ""
	}
	return pref.Source
}

func source(args []string, stdout, stderr io.Writer) int {
	return sourceCommand(args, stdout, stderr, prompt.Terminal(stdout))
}

func sourceCommand(args []string, stdout, stderr io.Writer, ui prompt.UI) int {
	const usage = "Usage: hs source show | set [HARNESS] | reset [--json] [--state-dir DIR]"
	flags := flag.NewFlagSet("source", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printOptions(flags, usage) }
	machine := flags.Bool("json", false, "emit JSON")
	dir := flags.String("state-dir", "", "absolute tool-state directory (default: user config directory/harness-sync)")
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		flags.SetOutput(stdout)
		flags.Usage()
		return 0
	}
	if len(args) == 0 || (args[0] != "show" && args[0] != "set" && args[0] != "reset") {
		flags.SetOutput(plainLog{stderr})
		flags.Usage()
		return 2
	}
	action := args[0]
	args = args[1:]
	selected := ""
	if action == "set" && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		selected = args[0]
		args = args[1:]
	}
	if code, done := parseOptions(flags, args, stdout); done {
		return code
	}
	root, err := preferenceDir(*dir)
	var preference state.Preference
	if err == nil {
		preference, err = state.ReadPreference(root)
	}
	if err == nil && action == "reset" {
		err = syncer.ResetSource(root)
		preference = state.Preference{Version: 1}
	}
	if err == nil && action == "set" {
		previous := preference
		if selected == "" {
			if *machine || ui == nil {
				err = fmt.Errorf("provide a harness: hs source set HARNESS")
			} else {
				selected, err = pickSource(ui, stdout, root, activeSource(preference), false)
			}
		}
		if errors.Is(err, prompt.ErrCanceled) {
			message(stdout, info, "Canceled.")
			return 130
		}
		if err == nil {
			preference, err = state.NewPreference(selected)
			if err == nil && model.OfflineAdapter(selected) {
				q, _, inspectErr := syncInventory(&preview{}, selected, inventoryOptions{StateRoot: root})
				err = inspectErr
				if err == nil {
					err = q.CheckRoutes()
				}
			}
		}
		if err == nil {
			err = syncer.SetSourceIfCurrent(root, preference, previous)
		}
	}
	result := struct {
		Assistance    *assistance `json:"assistance,omitempty"`
		FormatVersion int         `json:"format_version"`
		Source        string      `json:"source"`
		Note          string      `json:"note,omitempty"`
		StateDir      string      `json:"state_dir"`
		Errors        []string    `json:"errors"`
		ExitCode      int         `json:"exit_code"`
	}{FormatVersion: 1, Source: preference.Source, StateDir: root, Errors: []string{}}
	retired := state.RetiredError(preference.Source)
	if retired != nil && err == nil {
		result.Note = retired.Error() + " Choose another default with hs source set HARNESS."
	}
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		result.ExitCode = 3
		result.Assistance = incident("source", "", syncer.Report{Exit: 3, Source: preference.Source}, err)
		if action == "reset" || selected != "" {
			result.Assistance.save(*dir)
		} else {
			result.Assistance.Effects = "read_only"
		}
	}
	var outputErr error
	if *machine {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		outputErr = enc.Encode(result)
		stderr = plainLog{stderr}
	} else if err != nil {
		_, outputErr = message(stderr, failure, err)
	} else {
		label := harnessName(preference.Source)
		if preference.Source == "" {
			label = "Not configured"
		}
		o := newOutput(stdout)
		if o.rich {
			o.heading("Default source", label, info)
			if retired != nil {
				o.styled(warning, "Warning: %s", retired)
				o.line("Choose another default with:")
				o.command("hs source set HARNESS")
			}
			outputErr = o.flush(stdout)
		} else {
			_, outputErr = message(stdout, bold, "Default source:", label)
			if outputErr == nil && result.Note != "" {
				_, outputErr = message(stdout, warning, result.Note)
			}
		}
	}
	if outputErr != nil {
		message(stderr, failure, outputErr)
		return 3
	}
	if !*machine {
		result.Assistance.offer(stderr, ui, *dir, "", false)
	}
	return result.ExitCode
}
