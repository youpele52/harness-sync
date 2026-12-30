package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"harness-sync/internal/claude"
	"harness-sync/internal/codex"
	"harness-sync/internal/inspection"
	"harness-sync/internal/mdsource"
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
		printOptions(flags, `Usage: hs inventory [options]
  hs inventory --source HARNESS
  hs inventory --render-target HARNESS
  hs --status --inspect-target HARNESS --target-root DIR

Read-only diagnostics. For a sync preview use hs --dry-run.`)
	}
	dryRun := flags.Bool("dry-run", false, "preview source inventory without writing")
	status := flags.Bool("status", false, "show restricted target status without writing; not overall sync health")
	root := flags.String("source-root", "", "selected source directory (defaults depend on the selected source)")
	machine := flags.Bool("report", false, "alias for --json")
	flags.BoolVar(machine, "json", false, "emit JSON")
	verbose := flags.Bool("verbose", false, "include source warnings, rendered profiles and detailed checks")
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
	flags.Var(&targetRoots, "target-root-for", "override a destination config root (repeatable)")
	targetSkillRoot := flags.String("target-skills-root", "", "absolute existing Codex skill root override for --inspect-target codex")
	prune := flags.Bool("prune", false, "include record-matching stale candidates in restricted inspection only; never deletes")
	if code, done := parseOptions(flags, args, stdout); done {
		return code
	}
	if err := state.RetiredError(*renderTarget); err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	if notSynced := mdsource.AgentsNotSynced(*renderTarget); notSynced != "" {
		fmt.Fprintln(stderr, notSynced)
		return 2
	}
	targets, targetErr := resolveTargetSpecs(inspectTargets, *targetRoot, targetRoots, *targetSkillRoot)
	if targetErr != nil {
		fmt.Fprintln(stderr, targetErr)
		return 2
	}
	if *dryRun == *status || (*status && len(inspectTargets) == 0) || (*preparePi && !*previewPiFlag && !inspectTargets.contains("pi")) || (*piRoot != "" && !*previewPiFlag) || (*previewPiFlag && (*renderTarget != "" || len(inspectTargets) != 0)) || (len(inspectTargets) == 0 && *prune) || (len(inspectTargets) != 0 && *renderTarget != "") {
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
		// Legacy, non-writing OpenCode inventory diagnostics retain their own
		// default format. Sync and source selection never infer a preference.
		if preference.Source == "" && *sourceOverride == "" {
			selected = "opencode"
		} else {
			selected, err = state.ResolveSource(preference, *sourceOverride)
		}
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
		err = printInventory(stdout, r, *verbose)
		if err == nil {
			_, err = fmt.Fprintln(stderr, message)
		}
	} else if err != nil {
		_, err = fmt.Fprintln(stderr, err)
	} else {
		err = printInventory(stdout, r, *verbose)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 3
	}
	return r.ExitCode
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
