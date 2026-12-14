package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/legacy"
	"harness-sync/internal/pi"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

// Main is the user-facing entry point. Keep diagnostic commands on their
// own parser so an incomplete inspection cannot become a write request.
func Main(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "source", "version", "--version", "legacy-inspect", "detect":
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
		fmt.Fprintln(fs.Output(), `Usage: hs [sync] [options]
  hs                     Sync installed targets from the chosen source
  hs --dry-run           Preview the same operations without writes
  hs --status            Check for drift without writes
  hs detect --json       Inspect installation candidates
  hs source show | set HARNESS | reset
  hs inventory --help    Source and restricted destination diagnostics
  hs legacy-inspect --source-root DIR --home DIR [--json]
  hs version [--json]
Options:`)
		fs.PrintDefaults()
	}
	fs.StringVar(&f.source, "source", "", "one-run source override")
	fs.StringVar(&f.root, "source-root", "", "source config root")
	fs.StringVar(&f.state, "state-dir", "", "absolute ownership and backup directory")
	fs.Var(&f.targets, "target", "select a target (repeatable; defaults to installed candidates)")
	fs.Var(&f.named, "target-root-for", "HARNESS=ABSOLUTE_DIR (repeatable)")
	fs.StringVar(&f.targetRoot, "target-root", "", "absolute root for a single --target")
	fs.StringVar(&f.skillRoot, "target-skills-root", "", "override Codex shared skill directory")
	fs.BoolVar(&f.dry, "dry-run", false, "show the proposed sync without writing")
	fs.BoolVar(&f.status, "status", false, "read-only check; exit 3 for drift or conflict")
	fs.BoolVar(&f.prune, "prune", false, "remove only stale verified managed outputs")
	fs.BoolVar(&f.prepare, "prepare-pi-agents", false, "write Pi agent definitions without verified extension support")
	fs.BoolVar(&f.bootstrap, "bootstrap", false, "explicitly install/check the Pi extension and prepare agents")
	fs.BoolVar(&f.migrate, "migrate-python", false, "explicitly migrate matching Python links after stopping the old writer")
	fs.BoolVar(&f.copy, "copy-skills", false, "use copies for new skills (default on Windows)")
	fs.BoolVar(&f.switchSource, "switch-source", false, "confirm a source change and retarget owned links")
	fs.BoolVar(&f.machine, "json", false, "emit JSON")
	fs.BoolVar(&f.machine, "report", false, "emit JSON")
	fs.IntVar(&f.workers, "workers", 4, "maximum concurrent destinations (1-8)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() != 0 || f.status && f.dry || f.status && f.bootstrap || f.workers < 1 || f.workers > 8 {
		fs.Usage()
		return 2
	}
	report, err := f.run()
	if err != nil {
		report.Status = "error"
		report.Errors = []string{err.Error()}
		report.Exit = 3
	}
	if f.machine {
		err = json.NewEncoder(stdout).Encode(report)
	} else {
		err = printSync(stdout, report)
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 3
	}
	return report.Exit
}

type syncFlags struct {
	source, root, state, targetRoot, skillRoot                                   string
	targets                                                                      targetNames
	named                                                                        rootOverrides
	dry, status, prune, prepare, bootstrap, migrate, copy, switchSource, machine bool
	workers                                                                      int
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
	source, err := state.ResolveSource(pref, f.source)
	if err != nil {
		return r, err
	}
	r.Source = source
	targets, warnings, err := f.selectTargets(source)
	if err != nil {
		return r, err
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
	var input inspection.Request
	var inv preview
	inventory := inventoryOptions{Root: f.root, StateRoot: dir, Targets: targets, PreparePi: prepare, Status: f.status, Prune: f.prune && !f.status, SyncInput: &input}
	if err := inspectSelected(&inv, source, inventory); err != nil {
		return r, err
	}
	if len(targets) == 0 {
		r.Status = "no_targets"
		r.Warnings = append(warnings, "No installed targets selected. Use --target HARNESS to select explicitly.")
		return r, nil
	}
	opts := syncer.Options{Input: input, DryRun: f.dry, Workers: f.workers, Copy: f.copy, Switch: f.switchSource, Migrate: f.migrate, Bootstrap: f.bootstrap}
	opts.Revalidate = func() error {
		if f.source == "" {
			latest, err := state.ReadPreference(dir)
			if err != nil || latest != pref {
				return fmt.Errorf("source preference changed; retry")
			}
		}
		var checked inspection.Request
		invOpts := inventory
		invOpts.SyncInput = &checked
		if err := inspectSelected(&preview{}, source, invOpts); err != nil {
			return err
		}
		if !reflect.DeepEqual(input, checked) {
			return fmt.Errorf("source definitions changed; retry sync")
		}
		return nil
	}
	if f.migrate {
		home, err := os.UserHomeDir()
		if err != nil {
			return r, err
		}
		codex, err := resolveCodexRoot("")
		if err != nil {
			return r, err
		}
		piRoot, err := resolvePiRoot("")
		if err != nil {
			return r, err
		}
		opts.LegacyRoots = legacy.Roots{Source: inv.Root, Home: home, Codex: codex, Pi: piRoot}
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

func printSync(out io.Writer, r syncer.Report) error {
	var s strings.Builder
	fmt.Fprintf(&s, "%s: %s from %s to %v (%d planned, %d completed)\n", r.Mode, r.Status, r.Source, r.Targets, len(r.Operations), len(r.Completed))
	for _, op := range r.Operations {
		fmt.Fprintf(&s, "  %s %s %s: %q\n", op.Target, op.Action, op.Kind, op.Destination)
	}
	for _, path := range r.Stale {
		fmt.Fprintf(&s, "  stale at preflight: %q\n", path)
	}
	for _, c := range r.Conflicts {
		fmt.Fprintf(&s, "  conflict %q: %s\n", c.Destination, c.Reason)
	}
	if r.Backup != "" {
		fmt.Fprintf(&s, "Backup: %q\n", r.Backup)
	}
	for _, w := range r.Warnings {
		fmt.Fprintln(&s, "Note:", w)
	}
	for _, msg := range r.Errors {
		fmt.Fprintln(&s, "Error:", msg)
	}
	_, err := io.WriteString(out, s.String())
	return err
}
