package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"reflect"
	"sort"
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
	return mainWithUI(args, stdout, stderr, prompt.Terminal(stdout))
}

func mainWithUI(args []string, stdout, stderr io.Writer, ui prompt.UI) int {
	if len(args) > 0 {
		switch args[0] {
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
	fs := flag.NewFlagSet("hs sync", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		printOptions(fs, `Usage: hs [sync] [options]
  hs                     Choose a default or use a different source once
  hs --dry-run           Preview the same operations without writes
  hs --status            Check for drift without writes
  hs detect              List automatic and manual candidates
  hs source show | set [HARNESS] | reset
  hs --import-from NAME  Bring authored items into the saved default
  hs inventory --help    Source and restricted destination diagnostics
  hs legacy-inspect --source-root DIR --home DIR [--json]
  hs version [--json]`)
	}
	fs.StringVar(&f.importFrom, "import-from", "", "copy independent definitions into the saved default")
	fs.StringVar(&f.source, "source", "", "one-run source override")
	fs.StringVar(&f.root, "source-root", "", "source config root")
	fs.StringVar(&f.state, "state-dir", "", "absolute ownership and backup directory")
	fs.Var(&f.targets, "target", "select a destination (repeatable)")
	fs.Var(&f.named, "target-root-for", "override a destination config root (repeatable)")
	fs.StringVar(&f.targetRoot, "target-root", "", "absolute root for a single --target")
	fs.StringVar(&f.skillRoot, "target-skills-root", "", "override Codex shared skill directory")
	fs.BoolVar(&f.dry, "dry-run", false, "show the proposed sync without writing")
	fs.BoolVar(&f.status, "status", false, "read-only check; exit 3 for drift or conflict")
	fs.BoolVar(&f.prune, "prune", false, "remove only stale verified managed outputs")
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
		f.ui = ui
		f.out = stdout
	}
	report, err := f.run()
	if errors.Is(err, prompt.ErrCanceled) || errors.Is(err, syncer.ErrCanceled) || report.Status == "canceled" {
		fmt.Fprintln(stdout, "Canceled.")
		return 130
	}
	if err != nil {
		report.Status = "error"
		report.Errors = []string{err.Error()}
		report.Exit = 3
	}
	if f.machine {
		err = json.NewEncoder(stdout).Encode(report)
	} else {
		err = printSummary(stdout, report, f.verbose)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 3
	}
	return report.Exit
}

type syncFlags struct {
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
		return f.importItems(dir, pref, r)
	}
	source, err := state.ResolveSource(pref, f.source)
	if err != nil {
		return r, err
	}
	r.Source = source
	targets, warnings, err := f.selectTargets(source)
	if err != nil {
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
		return r, err
	}
	saveChoice := func(report syncer.Report) error {
		if err := f.confirm(report, first, len(input.Portability.Shared), len(input.Agents)); err != nil {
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
			fmt.Fprintln(f.out, "Default saved. Change it with hs source set.")
		}
		return nil
	}
	if len(targets) == 0 {
		if first && !f.dry {
			if err := saveChoice(r); err != nil {
				return r, err
			}
		}
		r.Status = "no_targets"
		r.Warnings = append(warnings, "No installed targets selected. Use --target HARNESS to select explicitly.")
		return r, nil
	}
	opts := syncer.Options{Input: input, ExcludedInputs: excluded, DryRun: f.dry, Workers: f.workers, Copy: f.copy, Switch: f.switchSource, Migrate: f.migrate, Bootstrap: f.bootstrap}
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
			opts.LegacyRoots = roots
		}
	}
	r = syncer.Run(opts)
	r.Warnings = append(warnings, r.Warnings...)
	return r, nil
}

func (f syncFlags) selectTargets(source string) ([]inspection.Target, []string, error) {
	var warnings []string
	if f.targetRoot != "" {
		if len(f.targets) != 1 || len(f.named) > 0 || !filepath.IsAbs(f.targetRoot) {
			return nil, nil, fmt.Errorf("--target-root needs one --target and an absolute directory")
		}
		f.named = rootOverrides{f.targets[0]: filepath.Clean(f.targetRoot)}
	}
	if len(f.targets) == 0 {
		for name := range f.named {
			f.targets = append(f.targets, name)
		}
	}
	for name := range f.named {
		if !f.targets.contains(name) {
			return nil, nil, fmt.Errorf("unselected root override for %s", name)
		}
	}
	auto := len(f.targets) == 0
	detection := discover(f.named, desktopDirs)
	if len(detection.Errors) > 0 {
		return nil, nil, errors.New(strings.Join(detection.Errors, "; "))
	}
	var result []inspection.Target
	for _, d := range detection.Harnesses {
		if auto {
			if d.Name == source {
				continue
			}
			if !d.AutoTarget || d.State != "unverified" {
				if d.State != "not_found_in_checked_locations" {
					warnings = append(warnings, "skipped "+d.Name+": configuration or ambiguous launcher alone is insufficient; use --target to opt in")
				}
				continue
			}
		} else if !f.targets.contains(d.Name) {
			continue
		}
		if d.Name == source {
			return nil, nil, fmt.Errorf("source cannot target itself")
		}
		if strings.HasPrefix(d.RootResolution, "invalid") || strings.HasPrefix(d.RootResolution, "unknown") {
			return nil, nil, fmt.Errorf("%s: %s", d.Name, d.RootResolution)
		}
		t := inspection.Target{Name: d.Name, Root: d.Root}
		if d.Name == "codex" {
			t.SkillsRoot = f.skillRoot
		}
		result = append(result, t)
	}
	if f.skillRoot != "" && (!filepath.IsAbs(f.skillRoot) || !f.targets.contains("codex")) {
		return nil, nil, fmt.Errorf("--target-skills-root requires an explicit Codex target and absolute path")
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, warnings, nil
}
