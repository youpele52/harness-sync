package cli

import (
	"io"
	"path/filepath"
	"runtime"
	"strings"

	"harness-sync/internal/syncer"
)

func reportTone(status string) tone {
	switch status {
	case "synced", "clean", "ok", "recovered":
		return success
	case "partial", "drift", "stale", "review", "no_targets", "canceled":
		return warning
	case "conflict", "incomplete", "bootstrap_failed", "rolled_back", "recovery_required", "error", "blocked", "failed", "needs_attention":
		return failure
	}
	return info
}

func harnessLabels(ids []string) string {
	var names strings.Builder
	for i, id := range ids {
		if i != 0 {
			names.WriteString(", ")
		}
		names.WriteString(harnessName(id))
	}
	return names.String()
}

func (o *output) reportField(label, value string) {
	if o.rich {
		o.row(label, value)
	} else {
		o.line("%s: %s", label, value)
	}
}

func printSummary(out io.Writer, r syncer.Report, f syncFlags) error {
	o := newOutput(out)
	o.summary(r, f)
	return o.flush(out)
}

func showsRecovery(r syncer.Report) bool {
	return r.Status == "recovery_required" || r.FailureCode == "recovery_required"
}

func (o *output) summary(r syncer.Report, f syncFlags) {
	mode := map[string]string{"sync": "Sync", "dry-run": "Dry run", "status": "Status", "import": "Import", "import-preview": "Import preview"}[r.Mode]
	result := map[string]string{
		"partial": "Local conflicts skipped", "rolled_back": "Rolled back", "recovery_required": "Recovery required",
		"clean": "Up to date", "planned": "Preview only", "synced": "Complete", "stale": "Stale items retained",
		"conflict": "Blocked by conflicts", "drift": "Changes detected", "error": "Failed", "incomplete": "Incomplete",
		"bootstrap_failed": "Pi setup failed", "no_targets": "No targets selected",
	}[r.Status]
	o.heading(mode, result, reportTone(r.Status))
	if r.Source != "" {
		o.reportField("Source", harnessName(r.Source))
	}
	if o.rich && len(r.Targets) > 0 && (r.Status == "clean" || r.Status == "error") {
		o.row("Targets", harnessLabels(r.Targets))
	}
	switch r.Status {
	case "rolled_back":
		if o.rich && r.Mode == "import" {
			o.line("The import failed. Verified file changes were reversed; check the cause before retrying.")
		} else {
			o.line("The sync failed. Verified file changes were reversed; check the cause before retrying.")
		}
	case "recovery_required":
		if !o.rich {
			o.line("Preserve the backup and pending marker. Inspect hs rollback --recover --dry-run.")
		}
	case "conflict":
		o.line("%s. No changes applied.", countLabel(len(r.Conflicts), "conflict"))
	case "synced", "partial", "incomplete", "bootstrap_failed":
		o.line("%d of %d changes completed.", len(r.Completed), len(r.Operations))
		if o.rich && r.Status == "bootstrap_failed" {
			o.styled(warning, "Pi extension or settings changes may remain.")
		}
	case "planned", "drift":
		o.line("%s planned. No files written.", countLabel(len(r.Operations), "change"))
	case "clean":
		o.line("%s checked. No changes needed.", countLabel(len(r.Targets), "destination"))
	case "stale":
		if o.rich {
			o.line("No destination changes applied.")
		}
	}
	if o.rich && showsRecovery(r) {
		o.recovery(f.state)
	}
	o.list("Errors", r.Errors, len(r.Errors))
	o.changes(r, f.verbose)
	if r.Status == "incomplete" || r.Status == "bootstrap_failed" {
		o.list("Completed before failure", r.Completed, len(r.Completed))
	}
	o.conflicts(r.Conflicts, f.verbose)
	o.summaryPaths("Stale at preflight", r.Stale, f.verbose)
	o.summaryPaths("Kept", r.Kept, f.verbose)
	if r.Backup != "" {
		o.section("Backup")
		o.line("  %s", o.path(r.Backup))
	}
	o.reportNotes(r, f)
	if r.Mode == "import" && r.Status == "synced" {
		if o.rich {
			o.block(info, "Next step")
		}
		o.line("Run hs again to distribute imported items.")
	}
}

func (o *output) summaryPaths(title string, items []string, verbose bool) {
	limit := len(items)
	if !verbose {
		limit = min(limit, 4)
	}
	if limit == 0 {
		return
	}
	o.section(title)
	for _, path := range items[:limit] {
		o.line("  %s", o.path(path))
	}
	if limit < len(items) {
		o.line("  + %d more. Add --verbose for all details.", len(items)-limit)
	}
}

func (o *output) recovery(stateDir string) {
	o.block(failure, "Interrupted run")
	o.line("Preserve the backup and pending marker. Inspect recovery before retrying:")
	o.recoveryCommand(stateDir)
}

func (o *output) recoveryCommand(stateDir string) {
	command := "hs rollback --recover --dry-run"
	if stateDir != "" {
		arg := shellQuote(filepath.Clean(stateDir), runtime.GOOS)
		if !printableCommand(arg, runtime.GOOS) {
			o.line("Use %s with the same --state-dir as this run.", command)
			return
		}
		command += " --state-dir " + arg
	}
	o.command(command)
}

func (o *output) diffText(text string) {
	if o.rich {
		o.literal(text)
		o.WriteByte('\n')
		return
	}
	for line := range strings.SplitSeq(text, "\n") {
		o.line("%s", line)
	}
}

func (o *output) findings(issues []finding, f diagnosticFlags) {
	if len(issues) == 0 {
		return
	}
	limit := len(issues)
	if !f.verbose {
		limit = min(limit, 8)
	}
	o.section("Findings")
	for _, issue := range issues[:limit] {
		var details strings.Builder
		for _, part := range []string{harnessName(issue.Harness), issue.Item, issue.Path} {
			if part != "" {
				details.WriteString(part)
				details.WriteString(": ")
			}
		}
		details.WriteString(issue.Message)
		if !o.rich {
			if issue.Remedy != "" {
				details.WriteByte(' ')
				details.WriteString(issue.Remedy)
			}
			o.line("  %s: %s", issue.Severity, details.String())
			continue
		}
		style := info
		switch issue.Severity {
		case "error":
			style = failure
		case "warning":
			style = warning
		}
		o.styled(style, "  %s: %s", strings.ToUpper(issue.Severity), details.String())
		if issue.Code == "pending" {
			o.line("    Keep backups. Inspect recovery:")
			o.recoveryCommand(f.state)
		} else if issue.Remedy != "" {
			o.line("    %s", issue.Remedy)
		}
	}
	if limit < len(issues) {
		o.line("  + %d more. Add --verbose for all details.", len(issues)-limit)
	}
}
