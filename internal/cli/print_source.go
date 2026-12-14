package cli

import (
	"fmt"
	"io"

	"harness-sync/internal/mdsource"
	"harness-sync/internal/opencode"
)

func printMarkdownAndInspection(out io.Writer, r preview, title string, inventory mdsource.Inventory) error {
	if err := printMarkdownSource(out, title, r.Root, inventory); err != nil {
		return err
	}
	if err := printMarkdownPortability(out, r.Portability); err != nil {
		return err
	}
	if err := printRendered(out, r); err != nil {
		return err
	}
	if r.Status != "" {
		if _, err := fmt.Fprintf(out, "Restricted status: %s\n", r.Status); err != nil {
			return err
		}
	}
	return printTargetInspection(out, r.TargetInspection)
}

func printMarkdownPortability(out io.Writer, result *opencode.Portability) error {
	if result == nil {
		return nil
	}
	if _, err := fmt.Fprintf(out, "Portable skill candidates: %v\n", result.Shared); err != nil {
		return err
	}
	for _, exclusion := range result.Excluded {
		if _, err := fmt.Fprintf(out, "Excluded %s: %s\n", exclusion.Name, exclusion.Reason); err != nil {
			return err
		}
	}
	for _, warning := range result.Warnings {
		if _, err := fmt.Fprintln(out, "Warning:", warning); err != nil {
			return err
		}
	}
	return nil
}

func printMarkdownSource(out io.Writer, title, root string, inventory mdsource.Inventory) error {
	if _, err := fmt.Fprintf(out, "%s source inventory (restricted subset; target inspection not implied): %s\nSkills: %v\nAgents: %v\n", title, root, inventory.Skills, inventory.Agents); err != nil {
		return err
	}
	for _, issue := range inventory.Issues {
		if _, err := fmt.Fprintf(out, "Skipped %s: %s\n", issue.Path, issue.Reason); err != nil {
			return err
		}
	}
	for _, warning := range inventory.Warnings {
		if _, err := fmt.Fprintln(out, "Warning:", warning); err != nil {
			return err
		}
	}
	return nil
}
