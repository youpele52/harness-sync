package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"harness-sync/internal/legacy"
)

func legacyInspection(args []string, out, stderr io.Writer) int {
	var roots legacy.Roots
	flags := flag.NewFlagSet("legacy-inspect", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { printOptions(flags, "Usage: hs legacy-inspect --source-root DIR --home DIR") }
	flags.StringVar(&roots.Source, "source-root", "", "absolute OpenCode source root (required)")
	flags.StringVar(&roots.Home, "home", "", "absolute home holding the legacy destinations (required)")
	flags.StringVar(&roots.Codex, "codex-home", "", "absolute legacy Codex override")
	flags.StringVar(&roots.Pi, "pi-root", "", "absolute legacy Pi override")
	verbose := flags.Bool("verbose", false, "show each record and destination")
	machine := flags.Bool("json", false, "emit JSON")
	if code, done := parseOptions(flags, args, out); done {
		return code
	}
	if roots.Source == "" || roots.Home == "" {
		flags.Usage()
		return 2
	}
	leftOut := map[string]bool{}
	roots.Skip = skipManaged(nil, false, func(path string, _ bool) { leftOut[path] = true })
	report := legacy.Inspect(roots)
	note := leftOutNote(len(leftOut))
	if note != "" && len(report.Errors) == 0 {
		report.Notes = append(report.Notes, note)
	}
	var err error
	if *machine {
		err = json.NewEncoder(out).Encode(report)
		stderr = plainLog{stderr}
	} else {
		o := newOutput(out)
		o.heading("Python sync records", "Read-only", info)
		counts := map[string]int{}
		var issues []string
		for _, item := range report.Entries {
			counts[item.Status]++
			if item.Status != "candidate" {
				issues = append(issues, fmt.Sprintf("%s  %s: %s", item.Status, o.path(item.Path), item.Reason))
			}
		}
		totals := o.table(tableColumn{"Status", 12}, tableColumn{"Records", 7})
		for _, item := range []struct{ id, label string }{{"candidate", "Matching"}, {"changed", "Changed"}, {"stale", "Stale"}, {"conflict", "Conflicts"}} {
			totals.pair(item.label, fmt.Sprint(counts[item.id]))
		}
		if *verbose {
			for _, item := range report.Entries {
				style := bold
				if item.Status != "candidate" {
					style = warning
				}
				o.block(style, harnessName(item.Harness)+" · "+item.Status)
				o.line("  %s", item.Path)
				o.line("  %s", item.Reason)
				if item.Destination != "" && item.Destination != item.Path {
					o.line("  Proposed: %s", item.Destination)
				}
			}
			o.notes(report.Notes, true)
		} else {
			sort.SliceStable(issues, func(i, j int) bool { return issues[i] < issues[j] })
			o.list("Review", issues, 6)
			o.line("")
			if note != "" && len(report.Errors) == 0 {
				o.line("%s", note)
			}
			o.line("Matching records are not proof of ownership. Add --verbose for all paths.")
		}
		err = o.flush(out)
		for _, msg := range report.Errors {
			message(stderr, failure, msg)
		}
	}
	if err != nil {
		message(stderr, failure, err)
		return 3
	}
	return report.ExitCode
}

func leftOutNote(n int) string {
	switch n {
	case 0:
		return ""
	case 1:
		return "1 linked or generated source item was left out. Any records of it are listed as stale."
	}
	return fmt.Sprintf("%d linked or generated source items were left out. Any records of them are listed as stale.", n)
}

// Probe only the selected source's conventional state location. The legacy
// reader independently checks all recorded paths and hashes before use.
func hasPythonManifest(source string) bool {
	dir := filepath.Join(source, ".harness-sync")
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return false
	}
	info, err = os.Lstat(filepath.Join(dir, "manifest.json"))
	return err == nil && info.Mode().IsRegular()
}

func pythonRoots(source string) (legacy.Roots, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return legacy.Roots{}, err
	}
	codex, err := resolveCodexRoot("")
	if err != nil {
		return legacy.Roots{}, err
	}
	piRoot, err := resolvePiRoot("")
	if err != nil {
		return legacy.Roots{}, err
	}
	return legacy.Roots{Source: source, Home: home, Codex: codex, Pi: piRoot}, nil
}
