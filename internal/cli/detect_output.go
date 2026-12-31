package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

func emitDetection(report detectionReport, machine, verbose bool, stdout, stderr io.Writer) int {
	var err error
	if machine {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		err = enc.Encode(report)
		stderr = plainLog{stderr}
	} else if len(report.Errors) > 0 {
		for _, problem := range report.Errors {
			if _, err = message(stderr, failure, problem); err != nil {
				break
			}
		}
	} else {
		err = printDetection(stdout, report, verbose)
	}
	if err != nil {
		message(stderr, failure, err)
		return 3
	}
	return report.ExitCode
}

func discoveryLabel(d detection) string {
	switch {
	case d.State == "unknown":
		return "Check failed"
	case d.State == "not_found_in_checked_locations":
		return "Not found"
	case d.AutoTarget:
		return "Automatic"
	default:
		return "Manual only"
	}
}

func printDetection(out io.Writer, report detectionReport, verbose bool) error {
	o := newOutput(out)
	auto := 0
	for _, d := range report.Harnesses {
		if d.AutoTarget {
			auto++
		}
	}
	o.heading("Harnesses", fmt.Sprintf("%d automatic / %d checked", auto, len(report.Harnesses)), info)
	o.line("")
	wide := o.width >= 64
	columns := []tableColumn{{"Harness", 18}, {"Installed", 9}, {"Selection", 12}, {"Config path", 11}}
	if !wide {
		columns = columns[:3]
	}
	table := o.table(columns...)
	plainRow := func(name, installed, selection, root string) {
		if wide && root != "" {
			o.row(name, fmt.Sprintf("%-11s%-14s%s", installed, selection, root))
		} else {
			o.row(name, fmt.Sprintf("%-11s%s", installed, selection))
		}
	}
	if !o.rich {
		plainRow("Harness", "Installed", "Selection", "Config path")
	}
	for _, d := range report.Harnesses {
		installed, root, style := "No", "", muted
		if d.launcherFound {
			installed, style = "Yes", success
			if wide && !d.rootUnknown {
				root = o.path(d.Root)
			}
		} else if d.launcherUnknown {
			installed, style = "Unknown", warning
		}
		name, selection := harnessName(d.Name), discoveryLabel(d)
		if !o.rich {
			plainRow(name, installed, selection, root)
		} else {
			values := [...]string{name, installed, selection, root}
			table.styledRow(1, style, values[:len(columns)]...)
		}
	}
	o.line("")
	o.line("Installed reflects launchers and desktop apps found in checked locations only.")
	o.line("Automatic sync excludes your source. Native support is unverified.")
	if o.rich {
		o.line("Preview an opt-in target (Kiro CLI V3 only):")
		o.command("hs --target droid --dry-run")
		o.command("hs --target kiro --dry-run")
	} else {
		o.line("Opt in with hs --target droid --dry-run or hs --target kiro --dry-run (V3 only).")
	}
	o.line("Personal files may also affect desktop or IDE sessions.")
	if !verbose {
		o.line("Add --verbose for checks and paths or --json for the full report.")
		return o.flush(out)
	}
	for _, d := range report.Harnesses {
		o.section(harnessName(d.Name) + "  (" + d.Name + ")")
		o.line("  Config: %s (%s)", d.Root, d.RootResolution)
		for _, note := range d.RootWarnings {
			o.styled(warning, "  Warning: %s", note)
		}
		for _, path := range d.CheckedScope {
			o.line("  Checked: %s", path)
		}
		for _, note := range d.Evidence {
			o.line("  Evidence: %s", note)
		}
		v := d.InstallationVerification
		o.line("  Installation: %s", v.Status)
		o.line("    %s", v.CheckedScope)
		o.line("    %s", v.Evidence)
		for _, c := range v.NamedChecks {
			o.line("  %s: %s", strings.ReplaceAll(c.Name, "_", " "), c.Status)
			if c.CandidateVersion != "" {
				o.line("    Version: %s", c.CandidateVersion)
			}
			o.line("    %s", c.Evidence)
			for _, path := range c.AttemptedPaths {
				o.line("    Tried: %s", path)
			}
		}
		for _, feature := range d.Capabilities {
			o.line("  %s: %s (source %s, target %s)", feature.Artifact, feature.Status, feature.SourceStatus, feature.TargetStatus)
			o.line("    %s", feature.CandidateRoot)
			o.line("    %s", feature.Documentation)
			for _, note := range feature.Evidence {
				o.line("    %s", note)
			}
		}
	}
	return o.flush(out)
}
