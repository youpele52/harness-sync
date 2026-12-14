package cli

import (
	"fmt"
	"io"

	"harness-sync/internal/plan"
)

func printTargetInspection(out io.Writer, inspection *plan.TargetInspection) error {
	if inspection == nil {
		return nil
	}
	if _, err := fmt.Fprintf(out, "Restricted target inspection (%s; ready for apply: %t):\n", inspection.Scope, inspection.ReadyForApply); err != nil {
		return err
	}
	if snap := inspection.SkillSnapshot; snap != nil {
		if _, err := fmt.Fprintf(out, "  portable skill trees: %d skills, %d entries, %d bytes; snapshot %s (not approval)\n", snap.Count, snap.Entries, snap.Bytes, snap.Digest); err != nil {
			return err
		}
	}
	for _, b := range inspection.PublicationBlockers {
		if _, err := fmt.Fprintf(out, "  blocked on %s: %s %s: %s\n", b.OS, b.Action, b.Kind, b.Reason); err != nil {
			return err
		}
	}
	if inspection.SourceTransition != nil {
		transition := inspection.SourceTransition
		if _, err := fmt.Fprintf(out, "  source transition: %s (selected %s; last applied %s): %s\n", transition.State, transition.Selected, transition.LastApplied, transition.Reason); err != nil {
			return err
		}
	}
	for _, capability := range inspection.Capabilities {
		target := capability.Target
		if target == "" {
			target = inspection.Target
		}
		if _, err := fmt.Fprintf(out, "  %s %s capability: %s (%s)\n", target, capability.Artifact, capability.Status, capability.Evidence); err != nil {
			return err
		}
	}
	if inspection.PiAgents != nil {
		if _, err := fmt.Fprintf(out, "  Pi agents: %s at %s (%s)\n", inspection.PiAgents.Status, inspection.PiAgents.Destination, inspection.PiAgents.Reason); err != nil {
			return err
		}
		for _, guidance := range inspection.PiAgents.SetupGuidance {
			if _, err := fmt.Fprintln(out, "  Pi setup guidance:", guidance); err != nil {
				return err
			}
		}
	}
	if inspection.PiFilteredView != nil {
		view := inspection.PiFilteredView
		if _, err := fmt.Fprintf(out, "  Pi filtered view: %s (source %s; reason %s; excluded %v)\n  %s\n", view.Path, view.Source, view.Reason, view.Excluded, view.Warning); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(out, "  Pi shared discovery root: %s (resolved %s; %s; identity %s; snapshot %s; %s)\n", view.SharedDiscovery.Path, view.SharedDiscovery.ResolvedPath, view.SharedDiscovery.Status, view.SharedDiscovery.Identity, view.SharedDiscovery.SnapshotSHA256, view.SharedDiscovery.Evidence); err != nil {
			return err
		}
		for _, match := range view.DirectoryRecordMatches {
			if _, err := fmt.Fprintf(out, "  Pi filtered directory record match (provenance unverified): %s\n", match.Path); err != nil {
				return err
			}
		}
	}
	if inspection.PiSettings != nil {
		settings := inspection.PiSettings
		if _, err := fmt.Fprintf(out, "  Pi settings: %s at %s (%q → %q; before hash %s; after hash %s)\n  untouched skill entries: %v; other fields: %v\n  %s\n", settings.Action, settings.Path, settings.Before, settings.After, settings.BeforeSHA256, settings.AfterSHA256, settings.UntouchedEntries, settings.UntouchedFields, settings.Reason); err != nil {
			return err
		}
		for _, discovery := range settings.ConfiguredDiscovery {
			if _, err := fmt.Fprintf(out, "  Pi configured discovery: %q (resolved %s; %s; identity %s; snapshot %s; %s)\n", discovery.Path, discovery.ResolvedPath, discovery.Status, discovery.Identity, discovery.SnapshotSHA256, discovery.Evidence); err != nil {
				return err
			}
		}
	}
	for _, skipped := range inspection.Skipped {
		if _, err := fmt.Fprintf(out, "  skipped %s %s %s: %s\n", skipped.Target, skipped.Artifact, skipped.Name, skipped.Reason); err != nil {
			return err
		}
	}
	for _, directory := range inspection.Directories {
		if _, err := fmt.Fprintf(out, "  candidate %s create-directory: %s (precondition %s)\n", directory.Target, directory.Destination, directory.Precondition); err != nil {
			return err
		}
	}
	for _, op := range inspection.Intents.Operations {
		if _, err := fmt.Fprintf(out, "  candidate %s %s: %s (%s; value %s; reviewed plan required %t; precondition %s identity %s target %s hash %s)\n", op.Target, op.Action, op.Destination, op.Kind, op.Value, op.RequiresReviewedPlan, op.Precondition.Kind, op.Precondition.Identity, op.Precondition.Target, op.Precondition.ContentSHA256); err != nil {
			return err
		}
	}
	for _, item := range inspection.RecordMatches {
		if _, err := fmt.Fprintf(out, "  unchanged %s record match (provenance unverified): %s\n", item.Target, item.Path); err != nil {
			return err
		}
	}
	for _, item := range inspection.StaleRecords {
		if _, err := fmt.Fprintf(out, "  stale %s: %s\n", item.Target, item.Path); err != nil {
			return err
		}
	}
	for _, conflict := range inspection.Intents.Conflicts {
		if _, err := fmt.Fprintf(out, "  conflict %s: %s (%s)\n", conflict.Target, conflict.Destination, conflict.Reason); err != nil {
			return err
		}
	}
	for _, warning := range inspection.Warnings {
		if _, err := fmt.Fprintln(out, "Warning:", warning); err != nil {
			return err
		}
	}
	return nil
}
