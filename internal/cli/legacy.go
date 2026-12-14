package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"

	"harness-sync/internal/legacy"
)

func legacyInspection(args []string, out, stderr io.Writer) int {
	var roots legacy.Roots
	flags := flag.NewFlagSet("legacy-inspect", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&roots.Source, "source-root", "", "absolute OpenCode source root (required)")
	flags.StringVar(&roots.Home, "home", "", "absolute home holding the legacy destinations (required)")
	flags.StringVar(&roots.Codex, "codex-home", "", "absolute legacy Codex override")
	flags.StringVar(&roots.Pi, "pi-root", "", "absolute legacy Pi override")
	machine := flags.Bool("json", false, "print a versioned read-only comparison")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if roots.Source == "" || roots.Home == "" || flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	report := legacy.Inspect(roots)
	var err error
	if *machine {
		err = json.NewEncoder(out).Encode(report)
	} else {
		for _, note := range report.Notes {
			if _, err = fmt.Fprintln(out, note); err != nil {
				return 3
			}
		}
		for _, item := range report.Entries {
			if _, err = fmt.Fprintf(out, "%s %s %s %q: %s", item.Status, item.Harness, item.Kind, item.Path, item.Reason); err != nil {
				return 3
			}
			if item.Destination != "" && item.Destination != item.Path {
				if _, err = fmt.Fprintf(out, "; proposed %q", item.Destination); err != nil {
					return 3
				}
			}
			if _, err = fmt.Fprintln(out); err != nil {
				return 3
			}
		}
		for _, msg := range report.Errors {
			fmt.Fprintln(stderr, msg)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 3
	}
	return report.ExitCode
}
