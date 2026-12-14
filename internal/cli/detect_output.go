package cli

import (
	"encoding/json"
	"fmt"
	"io"
)

func emitDetection(report detectionReport, machine bool, stdout, stderr io.Writer) int {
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
		err = printDetection(stdout, report)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 3
	}
	return report.ExitCode
}

func printDetection(out io.Writer, report detectionReport) error {
	if _, err := fmt.Fprintln(out, "Passive candidates (installation and capabilities unverified):"); err != nil {
		return err
	}
	for _, d := range report.Harnesses {
		if _, err := fmt.Fprintf(out, "%s: %s; candidate root %s (%s); automatic candidate: %t; checked %v; evidence %v\n", d.Name, d.State, d.Root, d.RootResolution, d.AutoTarget, d.CheckedScope, d.Evidence); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(out, "  installation verification: %s; %s (%s)\n", d.InstallationVerification.Status, d.InstallationVerification.CheckedScope, d.InstallationVerification.Evidence); err != nil {
			return err
		}
		for _, check := range d.InstallationVerification.NamedChecks {
			if _, err := fmt.Fprintf(out, "    check %s: %s; scope %q; attempted %q; candidate version %q (%s)\n", check.Name, check.Status, check.CheckedScope, check.AttemptedPaths, check.CandidateVersion, check.Evidence); err != nil {
				return err
			}
		}
		for _, feature := range d.Capabilities {
			if _, err := fmt.Fprintf(out, "  %s: %s; source %s; target %s; candidate root %s; %s (%v)\n", feature.Artifact, feature.Status, feature.SourceStatus, feature.TargetStatus, feature.CandidateRoot, feature.Documentation, feature.Evidence); err != nil {
				return err
			}
			for _, surface := range feature.Surfaces {
				if _, err := fmt.Fprintf(out, "    %s %s: %s (%s)\n", surface.Name, surface.Scope, surface.Status, surface.Evidence); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
