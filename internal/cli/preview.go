package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"harness-sync/internal/claude"
	"harness-sync/internal/codex"
	"harness-sync/internal/inspection"
	"harness-sync/internal/model"
	"harness-sync/internal/native"
	"harness-sync/internal/opencode"
	"harness-sync/internal/pi"
	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

type preview struct {
	FormatVersion    int                    `json:"format_version"`
	Scope            string                 `json:"scope"`
	Mode             string                 `json:"mode"`
	Status           string                 `json:"status,omitempty"`
	Root             string                 `json:"root"`
	Source           string                 `json:"source,omitempty"`
	SourceWarnings   []string               `json:"source_warnings,omitempty"`
	Claude           *claude.Inventory      `json:"claude_inventory,omitempty"`
	PiSource         *pi.SourceInventory    `json:"pi_source_inventory,omitempty"`
	CodexSource      *codex.SourceInventory `json:"codex_source_inventory,omitempty"`
	NativeSource     *native.Inventory      `json:"native_source_inventory,omitempty"`
	Canonical        *opencode.Inventory    `json:"canonical"`
	Portability      *opencode.Portability  `json:"portability"`
	RenderTarget     string                 `json:"render_target,omitempty"`
	RenderedAgents   []model.RenderedAgent  `json:"rendered_agents,omitempty"`
	RenderedTargets  []model.RenderedTarget `json:"rendered_targets,omitempty"`
	PiPreview        *piCandidatePreview    `json:"pi_preview,omitempty"`
	TargetInspection *plan.TargetInspection `json:"target_inspection,omitempty"`
	Errors           []string               `json:"errors"`
	ExitCode         int                    `json:"exit_code"`
}

// Run dispatches diagnostics and source preferences. Main handles normal sync.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "legacy-inspect" {
		return legacyInspection(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "detect" {
		return detect(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "source" {
		return source(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "version" {
		return version(args[1:], stdout, stderr)
	}
	if len(args) == 1 && args[0] == "--version" {
		return version(nil, stdout, stderr)
	}
	flags := flag.NewFlagSet("harness-sync", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(flags.Output(), "Usage: hs inventory [--source-root DIR] [--report]")
		fmt.Fprintln(flags.Output(), "       harness-sync --status --inspect-target HARNESS --target-root DIR [--report]")
		fmt.Fprintln(flags.Output(), "       harness-sync legacy-inspect --source-root DIR --home DIR [--json]")
		fmt.Fprintln(flags.Output(), "       harness-sync detect [--json]")
		fmt.Fprintln(flags.Output(), "       hs source show | set HARNESS | reset [--json] [--state-dir DIR]")
		fmt.Fprintln(flags.Output(), "       harness-sync version [--json]")
		fmt.Fprintln(flags.Output(), "Detect reports unverified candidates only; it does not establish installation or capabilities.")
		fmt.Fprintln(flags.Output(), "Inspect source inventories. Opt-in target inspections check only existing directories, cover a restricted target subset, and cannot authorize apply.")
		fmt.Fprintln(flags.Output(), "Reads directory skills and Markdown agents with restricted frontmatter; OpenCode also previews limited V1- or V2-shaped inline agents from one unambiguous JSON or JSONC config.")
		flags.PrintDefaults()
	}
	dryRun := flags.Bool("dry-run", false, "preview source inventory without writing")
	status := flags.Bool("status", false, "show restricted target status without writing; not overall sync health")
	root := flags.String("source-root", "", "selected source directory (defaults depend on the selected source)")
	machine := flags.Bool("report", false, "emit a versioned JSON source inventory report")
	renderTarget := flags.String("render-target", "", "illustrate agent rendering for another harness; not a target plan or permission verification")
	stateDir := flags.String("state-dir", "", "absolute tool-state directory (read-only)")
	sourceOverride := flags.String("source", "", "one-run source override (all non-OpenCode inventories are restricted subsets)")
	previewPiFlag := flags.Bool("preview-pi", false, "illustrate Pi agent capability and portable skills; not a target plan")
	preparePi := flags.Bool("prepare-pi-agents", false, "explicitly include unverified Pi agent preparation in a restricted preview")
	piRoot := flags.String("pi-root", "", "absolute Pi user configuration root for --preview-pi")
	var inspectTargets targetNames
	flags.Var(&inspectTargets, "inspect-target", "restricted target inspection; repeat for multiple targets (not an apply plan)")
	targetRoot := flags.String("target-root", "", "absolute existing target config root for one --inspect-target")
	var targetRoots rootOverrides
	flags.Var(&targetRoots, "target-root-for", "repeat HARNESS=ABSOLUTE_DIR to select roots for multiple targets")
	targetSkillRoot := flags.String("target-skills-root", "", "absolute existing Codex skill root override for --inspect-target codex")
	prune := flags.Bool("prune", false, "include record-matching stale candidates in restricted inspection only; never deletes")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	targets, targetErr := resolveTargetSpecs(inspectTargets, *targetRoot, targetRoots, *targetSkillRoot)
	if targetErr != nil {
		fmt.Fprintln(stderr, targetErr)
		return 2
	}
	if *dryRun == *status || flags.NArg() != 0 || (*status && len(inspectTargets) == 0) || (*preparePi && !*previewPiFlag && !inspectTargets.contains("pi")) || (*piRoot != "" && !*previewPiFlag) || (*previewPiFlag && (*renderTarget != "" || len(inspectTargets) != 0)) || (len(inspectTargets) == 0 && *prune) || (len(inspectTargets) != 0 && *renderTarget != "") {
		flags.Usage()
		return 2
	}
	r := preview{FormatVersion: 1, Scope: "source-inventory", Mode: "dry-run", Errors: []string{}}
	if *status {
		r.Mode = "status"
	}
	var err error
	stateRoot, err := preferenceDir(*stateDir)
	var preference state.Preference
	if err == nil {
		preference, err = state.ReadPreference(stateRoot)
	}
	var selected string
	if err == nil {
		selected, err = state.ResolveSource(preference, *sourceOverride)
	}
	if err == nil {
		err = inspectSelected(&r, selected, inventoryOptions{Root: *root, RenderTarget: *renderTarget, PreviewPi: *previewPiFlag, PreparePi: *preparePi, PiRoot: *piRoot, Targets: targets, StateRoot: stateRoot, Prune: *prune, Status: *status})
	}
	if err != nil {
		r.Errors, r.ExitCode = append(r.Errors, err.Error()), 3
		if len(inspectTargets) != 0 && r.Status == "" {
			r.Status = "error"
		}
	} else if r.TargetInspection != nil {
		r.Status, r.ExitCode = inspection.Status(r.TargetInspection, *status)
	}
	if *machine {
		encoder := json.NewEncoder(stdout)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(r)
	} else if err != nil && r.PiPreview != nil && r.Canonical != nil {
		message := err
		err = printPreview(stdout, r)
		if err == nil {
			_, err = fmt.Fprintln(stderr, message)
		}
	} else if err != nil {
		_, err = fmt.Fprintln(stderr, err)
	} else {
		err = printPreview(stdout, r)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 3
	}
	return r.ExitCode
}

func printPreview(out io.Writer, r preview) error {
	if r.CodexSource != nil {
		return printMarkdownAndInspection(out, r, "Codex", r.CodexSource.Inventory)
	}
	if r.NativeSource != nil {
		return printMarkdownAndInspection(out, r, r.NativeSource.Harness, r.NativeSource.Inventory)
	}
	if r.Claude != nil {
		return printMarkdownAndInspection(out, r, "Claude Code", *r.Claude)
	}
	if r.PiSource != nil {
		if err := printMarkdownAndInspection(out, r, "Pi", r.PiSource.Inventory); err != nil {
			return err
		}
		_, err := fmt.Fprintln(out, "Pi extension:", r.PiSource.Extension.Message)
		return err
	}
	scope := "targets not inspected"
	if r.TargetInspection != nil {
		scope = "restricted target inspection follows"
	}
	if _, err := fmt.Fprintf(out, "OpenCode source inventory (%s): %s\nSkills: %v\nAgents: %v\nPortable skills: %v\n", scope, r.Root, r.Canonical.Skills, r.Canonical.Agents, r.Portability.Shared); err != nil {
		return err
	}
	for _, issue := range r.Canonical.Skipped {
		if _, err := fmt.Fprintf(out, "Skipped %s: %s\n", issue.Path, issue.Reason); err != nil {
			return err
		}
	}
	for _, warning := range r.SourceWarnings {
		if _, err := fmt.Fprintln(out, "Warning:", warning); err != nil {
			return err
		}
	}
	if err := printRendered(out, r); err != nil {
		return err
	}
	if r.Status != "" {
		if _, err := fmt.Fprintf(out, "Restricted status: %s\n", r.Status); err != nil {
			return err
		}
	}
	if err := printTargetInspection(out, r.TargetInspection); err != nil {
		return err
	}
	if r.PiPreview != nil {
		p := r.PiPreview
		if _, err := fmt.Fprintf(out, "Pi illustration: %s\nPortable skills: %v\nSkill exposure: %s\nAgent definitions: %s at %s\n%s\nSettings illustration: %s at %s (%q → %q)\nUntouched skill entries: %v; other fields: %v\n%s\n%s\n", p.Scope, p.PortableSkills, p.ExposureStatus, p.Agents.Status, p.Agents.Destination, p.Agents.Reason, p.Settings.Action, p.Settings.Path, p.Settings.Before, p.Settings.After, p.Settings.UntouchedSkillEntries, p.Settings.UntouchedFields, p.Settings.Reason, p.Warning); err != nil {
			return err
		}
		for _, guidance := range p.Agents.SetupGuidance {
			if _, err := fmt.Fprintln(out, "Pi setup guidance:", guidance); err != nil {
				return err
			}
		}
	}
	for _, exclusion := range r.Portability.Excluded {
		if _, err := fmt.Fprintf(out, "Excluded %s: %s\n", exclusion.Name, exclusion.Reason); err != nil {
			return err
		}
	}
	for _, warning := range r.Portability.Warnings {
		if _, err := fmt.Fprintln(out, "Warning:", warning); err != nil {
			return err
		}
	}
	return nil
}

func resolveRoot(explicit string) (string, error) {
	if explicit != "" {
		return filepath.Abs(explicit)
	}
	if config := os.Getenv("XDG_CONFIG_HOME"); config != "" {
		if !filepath.IsAbs(config) {
			return "", fmt.Errorf("XDG_CONFIG_HOME must be absolute")
		}
		return filepath.Join(config, "opencode"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Abs(filepath.Join(home, ".config", "opencode"))
}
