package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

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

func source(args []string, stdout, stderr io.Writer) int {
	const usage = "Usage: hs source show | set HARNESS | reset [--json] [--state-dir DIR]"
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(stdout, usage)
		return 0
	}
	if len(args) == 0 || (args[0] != "show" && args[0] != "set" && args[0] != "reset") {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	action := args[0]
	args = args[1:]
	selected := "opencode"
	if action == "set" {
		if len(args) == 0 {
			fmt.Fprintln(stderr, usage)
			return 2
		}
		selected = args[0]
		args = args[1:]
	}
	flags := flag.NewFlagSet("source "+action, flag.ContinueOnError)
	flags.SetOutput(stderr)
	machine := flags.Bool("json", false, "emit versioned JSON")
	dir := flags.String("state-dir", "", "absolute tool-state directory (default: user config directory/harness-sync)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	root, err := preferenceDir(*dir)
	var preference state.Preference
	if err == nil && action != "show" {
		preference, err = state.NewPreference(selected)
		if err == nil {
			err = syncer.SetSource(root, preference)
		}
	} else if err == nil {
		preference, err = state.ReadPreference(root)
	}
	result := struct {
		FormatVersion int      `json:"format_version"`
		Source        string   `json:"source"`
		StateDir      string   `json:"state_dir"`
		Errors        []string `json:"errors"`
		ExitCode      int      `json:"exit_code"`
	}{FormatVersion: 1, Source: preference.Source, StateDir: root, Errors: []string{}}
	if err != nil {
		result.Errors = append(result.Errors, err.Error())
		result.ExitCode = 3
	}
	var outputErr error
	if *machine {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		outputErr = enc.Encode(result)
	} else if err != nil {
		_, outputErr = fmt.Fprintln(stderr, err)
	} else {
		_, outputErr = fmt.Fprintln(stdout, preference.Source)
	}
	if outputErr != nil {
		fmt.Fprintln(stderr, outputErr)
		return 3
	}
	return result.ExitCode
}
