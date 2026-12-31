package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"reflect"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/pi"
	"harness-sync/internal/prompt"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

// Main is the user-facing entry point. Keep diagnostic commands on their
// own parser so an incomplete inspection cannot become a write request.
func Main(args []string, stdout, stderr io.Writer) int {
	return mainWithUI(args, stdout, stderr, assistCaller(prompt.Terminal(stdout)))
}

func mainWithUI(args []string, stdout, stderr io.Writer, ui prompt.UI) int {
	if len(args) > 0 {
		switch args[0] {
		case "assist":
			return assistCommand(args[1:], stdout, stderr, ui)
		case "harness":
			return harnessCommand(args[1:], stdout, stderr, ui)
		case "update", "__update-installed":
			return updateCommand(args[1:], stdout, stderr, args[0] == "__update-installed", ui)
		case "__install-release":
			return installRelease(args[1:], plainLog{stdout}, plainLog{stderr})
		case "watch":
			return watchCommand(args[1:], stdout, stderr)
		case "rollback":
			return rollbackCommand(args[1:], stdout, stderr, ui)
		case "skill":
			return skillCommand(args[1:], stdout, stderr, ui)
		case "diff", "doctor", "validate":
			return diagnosticCommand(args[0], args[1:], stdout, stderr, ui)
		case "source":
			return sourceCommand(args[1:], stdout, stderr, ui)
		case "version", "--version", "legacy-inspect", "detect":
			return Run(args, stdout, stderr)
		case "inventory":
			return Run(append([]string{"--dry-run"}, args[1:]...), stdout, stderr)
		case "sync":
			args = args[1:]
		default:
			for _, arg := range args {
				key, _, _ := strings.Cut(arg, "=")
				switch strings.TrimLeft(key, "-") {
				case "inspect-target", "render-target", "preview-pi":
					return Run(args, stdout, stderr)
				}
			}
		}
	}
	var f syncFlags
	var resolve bool
	fs := flag.NewFlagSet("hs sync", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		printCommandOptions(fs, "Usage: hs [sync] [options]", []commandExample{
			{"hs", "Choose a default or use a different source once"},
			{"hs --dry-run", "Preview the same operations without writes"},
			{"hs --status", "Check for drift without writes"},
			{"hs watch [--dry-run]", "Watch source edits in the foreground"},
			{"hs rollback --list", "Review history before undo or recovery"},
			{"hs skill", "Read the bundled operating guide"},
			{"hs sync --resolve", "Review conflicts interactively"},
			{"hs assist", "Investigate a recent failure"},
			{"hs harness show", "Show assistance preferences"},
			{"hs doctor [--deep]", "Check local health and native evidence"},
			{"hs validate [--strict]", "Validate source and translations"},
			{"hs diff [--full]", "Compare planned outputs without writing"},
			{"hs detect", "List automatic and manual candidates"},
			{"hs source show | set [HARNESS] | reset", ""},
			{"hs --import-from NAME", "Bring authored items into the saved default"},
			{"hs inventory --help", "Source and restricted destination diagnostics"},
			{"hs legacy-inspect --source-root DIR --home DIR [--json]", ""},
			{"hs update [--check]", "Check or rebuild an installed hs"},
			{"hs version [--json]", ""},
		}, 23, `Factory Droid (--target droid) and Kiro CLI V3 (--target kiro) require
explicit selection. Offline file generation only: skills are copied, not
linked. Unverified restrictions can withhold items or block the whole sync.
Native defaults, user settings and project overrides remain in control.

For agents that block MCP, hs disables delegation in Antigravity and skips
the agent in Grok Build. Muse Code syncs agents even when it cannot enforce
delegation limits. Preview with --dry-run before syncing.

Set NO_COLOR for monochrome terminal reports. Pipe hs skill for raw Markdown.`)
	}
	fs.StringVar(&f.importFrom, "import-from", "", "copy independent definitions into the saved default")
	f.scopeFlags(fs)
	fs.BoolVar(&resolve, "resolve", false, "review local conflicts interactively before syncing")
	fs.BoolVar(&f.dry, "dry-run", false, "show the proposed sync without writing")
	fs.BoolVar(&f.status, "status", false, "read-only check; exit 3 for drift or conflict")
	fs.BoolVar(&f.prune, "prune", false, "remove only stale verified managed outputs; without --target, also unchanged files left for retired harnesses")
	fs.BoolVar(&f.prepare, "prepare-pi-agents", false, "write Pi agents without verifying the extension")
	fs.BoolVar(&f.bootstrap, "bootstrap", false, "install/check the Pi extension and prepare agents")
	fs.BoolVar(&f.migrate, "migrate-python", false, "convert matching Python links after stopping old jobs")
	fs.BoolVar(&f.copy, "copy-skills", false, "use copies for new skills (default on Windows)")
	fs.BoolVar(&f.switchSource, "switch-source", false, "confirm a source change and retarget owned links")
	fs.BoolVar(&f.verbose, "verbose", false, "show every operation, conflict and warning")
	fs.BoolVar(&f.machine, "json", false, "emit JSON")
	fs.BoolVar(&f.machine, "report", false, "alias for --json")
	fs.IntVar(&f.workers, "workers", 4, "maximum concurrent destinations (1-8)")
	if code, done := parseOptions(fs, args, stdout); done {
		return code
	}
	if f.status && f.dry || f.status && f.bootstrap || f.workers < 1 || f.workers > 8 {
		fs.Usage()
		return 2
	}
	if !f.machine {
		f.cleanup = &cleanupScope{}
		f.ui = ui
		f.out = stdout
	}
	var report syncer.Report
	var err error
	if resolve {
		if f.ui == nil || f.dry || f.status || f.prune || f.switchSource || f.bootstrap || f.migrate || f.importFrom != "" {
			fmt.Fprintln(stderr, "--resolve requires an interactive ordinary sync with a saved or explicit source")
			return 2
		}
		report, err = f.resolveConflicts()
	} else {
		report, err = f.run()
	}
	if errors.Is(err, prompt.ErrCanceled) || errors.Is(err, syncer.ErrCanceled) || report.Status == "canceled" {
		fmt.Fprintln(stdout, "Canceled.")
		return 130
	}
	if err != nil {
		report.Status = "error"
		report.Errors = errorLines(err)
		report.Exit = 3
	}
	advice := syncAssistance(f, report, err)
	if f.machine {
		err = json.NewEncoder(stdout).Encode(struct {
			syncer.Report
			Assistance *assistance `json:"assistance,omitempty"`
		}{report, advice})
	} else {
		err = printSummary(stdout, report, f)
	}
	if err != nil {
		message(plainLog{stderr}, failure, err)
		return 3
	}
	if !f.machine {
		advice.offer(stdout, f.ui, f.state, report.Source, showsRecovery(report))
	}
	if f.ui != nil && len(args) == 0 && report.Status == "synced" && report.Exit == 0 {
		automaticUpdate(stderr)
	}
	return report.Exit
}

func (f *syncFlags) scopeFlags(fs *flag.FlagSet) {
	fs.StringVar(&f.source, "source", "", "one-run source override")
	fs.StringVar(&f.root, "source-root", "", "source config root")
	fs.StringVar(&f.state, "state-dir", "", "absolute ownership and backup directory")
	fs.Var(&f.targets, "target", "select a destination (repeatable)")
	fs.Var(&f.named, "target-root-for", "override a destination config root (repeatable)")
	fs.StringVar(&f.targetRoot, "target-root", "", "absolute root for a single --target")
	fs.StringVar(&f.skillRoot, "target-skills-root", "", "override Codex shared skill directory")
}

type syncFlags struct {
	cleanup                                                *cleanupScope
	projection                                             *syncer.Projection
	reviewed                                               *syncer.Projection
	guard                                                  func(inspection.Request) error
	verbose                                                bool
	ui                                                     prompt.UI
	out                                                    io.Writer
	source, root, state, targetRoot, skillRoot, importFrom string
	targets                                                targetNames
	named                                                  rootOverrides
	dry, status, prune, prepare, bootstrap                 bool
	migrate, copy, switchSource, machine                   bool
	workers                                                int
}

func (f syncFlags) run() (syncer.Report, error) {
	r := syncer.Report{Version: 1, Mode: "sync"}
	if f.status {
		r.Mode = "status"
	} else if f.dry {
		r.Mode = "dry-run"
	}
	dir, err := preferenceDir(f.state)
	if err != nil {
		return r, err
	}
	pref, err := state.ReadPreference(dir)
	if err != nil {
		return r, err
	}
	explicit := f.source != ""
	first, err := f.choose(dir, pref)
	if err != nil {
		return r, err
	}
	if f.importFrom != "" {
		r.Mode = "import"
		if f.dry {
			r.Mode = "import-preview"
		}
		return f.importItems(dir, pref, r)
	}
	source, err := state.ResolveSource(pref, f.source)
	if err != nil {
		if pref.Source == "" && f.source == "" {
			r.FailureCode = "no_source"
		}
		return r, err
	}
	r.Source = source
	targets, warnings, err := f.selectTargets(source)
	if err != nil {
		r.FailureCode = "scope"
		return r, err
	}
	if source != pref.Source && pref.Source != "" {
		var filtered []inspection.Target
		for _, target := range targets {
			if target.Name != pref.Source {
				filtered = append(filtered, target)
				continue
			}
			if len(f.targets) > 0 || len(f.named) > 0 {
				return r, fmt.Errorf("use --import-from %s to bring items into your saved default", source)
			}
			warnings = append(warnings, "saved default protected; use --import-from "+source+" to bring items back")
		}
		targets = filtered
	}
	r.Warnings = warnings
	prepare := f.prepare || f.bootstrap
	var hasPi bool
	for _, spec := range targets {
		if spec.Name == "pi" {
			hasPi = true
			extension := pi.InspectExtension(spec.Root)
			if extension.Status == "unverified" {
				prepare = true
				warnings = append(warnings, extension.Message)
			}
		}
	}
	if !hasPi && prepare {
		return r, fmt.Errorf("Pi preparation requires a Pi target")
	}
	var inv preview
	inventory := inventoryOptions{Root: f.root, StateRoot: dir, Targets: targets, PreparePi: prepare, Status: f.status, Prune: f.prune && !f.status}
	input, excluded, err := syncInventory(&inv, source, inventory)
	if err != nil {
		r.FailureCode = "inventory"
		for _, t := range targets {
			r.Targets = append(r.Targets, t.Name)
		}
		return r, err
	}
	saveChoice := func(report syncer.Report) error {
		skills, agents := input.Counts()
		if err := f.confirm(report, first, skills, agents); err != nil {
			if errors.Is(err, prompt.ErrCanceled) {
				return syncer.ErrCanceled
			}
			return err
		}
		if first && !f.dry && !f.status {
			choice, err := state.NewPreference(source)
			if err != nil {
				return err
			}
			if err = syncer.SetSourceIfCurrent(dir, choice, pref); err != nil {
				return err
			}
			pref = choice
			message(f.out, success, "Default saved. Assistance follows this source unless you set an override.")
		}
		return nil
	}
	if len(targets) == 0 {
		if input.Offline("") {
			warnings = append(warnings, input.RouteWarnings("")...)
			for _, issue := range input.Issues {
				warnings = append(warnings, issue.Path+": "+issue.Reason)
			}
			for _, item := range input.Portability.Excluded {
				warnings = append(warnings, "excluded "+item.Name+": "+item.Reason)
			}
			r.Warnings = warnings
			if err := input.CheckRoutes(); err != nil {
				return r, err
			}
		}
		if first && !f.dry {
			if err := saveChoice(r); err != nil {
				return r, err
			}
		}
		r.Status = "no_targets"
		r.Warnings = append(warnings, "No installed targets selected. Use --target HARNESS to select explicitly.")
		if f.prune && !f.status {
			r.Warnings = f.nothingCleaned(input, pref.Source, dir, explicit, warnings)
		}
		return r, nil
	}
	if f.guard != nil {
		if err := f.guard(input); err != nil {
			return r, err
		}
	}
	retired, own := f.pruneCommand(source, pref.Source, explicit, targets)
	opts := syncer.Options{Projection: f.projection, Reviewed: f.reviewed, Input: input, ExcludedInputs: excluded, DryRun: f.dry, Workers: f.workers, Copy: f.copy, Switch: f.switchSource, Migrate: f.migrate, Bootstrap: f.bootstrap, AllTargets: len(f.targets) == 0, PruneCommand: retired, TargetCommand: own}
	if f.ui != nil && !explicit && !f.status && !f.machine {
		opts.Confirm = func(report syncer.Report) error {
			if !first && f.source == "" && (!report.SourceChanged || f.switchSource) {
				return nil
			}
			return saveChoice(report)
		}
	}
	opts.Revalidate = func() error {
		if !explicit || pref.Source != "" {
			latest, err := state.ReadPreference(dir)
			if err != nil || latest != pref {
				return fmt.Errorf("source preference changed; retry")
			}
		}
		checked, skip, err := syncInventory(&preview{}, source, inventory)
		if err != nil {
			return err
		}
		if f.guard != nil {
			if err := f.guard(checked); err != nil {
				return err
			}
		}
		if !reflect.DeepEqual(input, checked) || !reflect.DeepEqual(excluded, skip) {
			return fmt.Errorf("source definitions changed; retry sync")
		}
		return nil
	}
	if f.migrate || source == "opencode" && hasPythonManifest(inv.Root) {
		roots, rootErr := pythonRoots(inv.Root)
		if rootErr != nil && f.migrate {
			return r, rootErr
		}
		if rootErr == nil {
			m, err := savedManifest(dir)
			if err != nil {
				return r, err
			}
			// The same filter as syncInventory, which already reported what it skipped.
			if roots.Skip, err = skipRegistered(dir, skipManaged(m, false, func(string, bool) {})); err != nil {
				return r, err
			}
			opts.LegacyRoots = roots
		}
	}
	r = syncer.Run(opts)
	r.Warnings = append(warnings, r.Warnings...)
	return r, nil
}
