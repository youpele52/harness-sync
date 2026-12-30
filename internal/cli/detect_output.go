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
	} else if len(report.Errors) > 0 {
		for _, message := range report.Errors {
			if _, err = fmt.Fprintln(stderr, message); err != nil {
				break
			}
		}
	} else {
		err = printDetection(stdout, report, verbose)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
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
	o.line("Harnesses   %d automatic / %d checked", auto, len(report.Harnesses))
	o.line("")
	wide := o.width >= 64
	row := func(name, label, root string) {
		if wide {
			o.row(name, fmt.Sprintf("%-14s  %s", label, root))
		} else {
			o.row(name, label)
		}
	}
	row("Harness", "Selection", "Config path")
	for _, d := range report.Harnesses {
		row(harnessName(d.Name), discoveryLabel(d), o.path(d.Root))
	}
	o.line("")
	o.line("Automatic sync excludes your source. Native support is unverified.")
	if !verbose {
		o.line("Add --verbose for checks and paths or --json for the full report.")
		return o.flush(out)
	}
	for _, d := range report.Harnesses {
		o.section(harnessName(d.Name) + "  (" + d.Name + ")")
		o.line("  Config: %s (%s)", d.Root, d.RootResolution)
		for _, warning := range d.RootWarnings {
			o.line("  Warning: %s", warning)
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
			for _, surface := range feature.Surfaces {
				o.line("    %s %s: %s", surface.Name, surface.Scope, surface.Status)
				o.line("      %s", surface.Evidence)
			}
		}
	}
	return o.flush(out)
}
