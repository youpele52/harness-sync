package cli

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/pi"
	"harness-sync/internal/prompt"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

func (f syncFlags) importItems(dir string, pref state.Preference, r syncer.Report) (syncer.Report, error) {
	if f.source != "" || f.status || f.migrate || f.bootstrap || f.prune || f.switchSource || len(f.targets) > 0 || len(f.named) > 0 || f.targetRoot != "" || f.skillRoot != "" {
		return r, fmt.Errorf("--import-from only accepts an independent source and the saved default; no sync, prune or switch options")
	}
	for _, name := range []string{f.importFrom, pref.Source} {
		if err := state.RetiredError(name); err != nil {
			return r, err
		}
	}
	if pref.Source == "" || pref.Source == f.importFrom {
		if pref.Source == "" {
			return r, errSameDefault
		}
		return r, importHint(errSameDefault, dir, f.root)
	}
	if _, err := state.NewPreference(f.importFrom); err != nil {
		return r, err
	}
	r.Source = f.importFrom
	m, err := savedManifest(dir)
	if err != nil {
		return r, err
	}
	var dest inspection.Request
	ignored := 0
	if err := inspectSelected(&preview{}, pref.Source, inventoryOptions{SyncInput: &dest, StateRoot: dir, Skip: independent(m, &ignored, false, nil)}); err != nil {
		return r, fmt.Errorf("cannot inspect saved default %s: %w", pref.Source, err)
	}
	if len(dest.Issues) > 0 {
		return r, fmt.Errorf("resolve skipped definitions in the default before importing: %s", dest.Issues[0].Path)
	}
	root := dest.Roots[0]
	roots := []string{root}
	if pref.Source == "codex" {
		if _, err := os.Lstat(dest.Skills); err == nil {
			roots = append(roots, dest.Skills)
		} else if !os.IsNotExist(err) {
			return r, err
		}
	}
	prepare := pref.Source != "pi" || pi.InspectExtension(root).Status == "unverified"

	collect := func() (inspection.Request, int, error) {
		var input inspection.Request
		current, err := savedManifest(dir)
		if err != nil {
			return input, 0, err
		}
		if !reflect.DeepEqual(current, m) {
			return input, 0, fmt.Errorf("ownership changed; retry import")
		}
		skipped := 0
		var source preview
		err = inspectSelected(&source, f.importFrom, inventoryOptions{SyncInput: &input, StateRoot: dir, Root: f.root, Skip: independent(m, &skipped, true, nil), PreparePi: prepare, Targets: []inspection.Target{{Name: pref.Source, Root: root}}})
		if source.Canonical != nil && mdsource.PolicyTargetFor(inspection.Renderer(pref.Source)) == nil {
			// Older harnesses get no limits, so also name those set for every agent.
			for _, render := range input.Rendered {
				for i := range render.Agents {
					for _, field := range source.Canonical.ConfigLimits {
						render.Agents[i].Warnings = append(render.Agents[i].Warnings, fmt.Sprintf("source field %q %s is not translated", field, mdsource.TopLevel))
					}
				}
			}
		}
		return input, skipped, err
	}
	input, skipped, err := collect()
	if err != nil {
		return r, err
	}
	skills := len(input.Eligible(pref.Source))
	if err := input.CheckRoutes(); err != nil {
		r.Warnings = append(r.Warnings, input.RouteWarnings(pref.Source)...)
		for _, issue := range input.Issues {
			r.Warnings = append(r.Warnings, issue.Path+": "+issue.Reason)
		}
		return r, err
	}
	if !prepare && skills == 0 {
		return r, fmt.Errorf("configure pi-subagents before importing agents into Pi")
	}
	agents := len(input.Agents)
	for _, render := range input.Rendered {
		agents = len(render.Agents)
	}
	opts := syncer.Options{Input: input, DryRun: f.dry, Workers: f.workers, Copy: true, ImportInto: pref.Source, ImportRoots: roots}
	if agents+skills == 0 {
		if pref.Source == "grok" && len(input.Agents) > 0 {
			// Even a refused import may leave an older agent visible to Grok.
			opts.DryRun = true
			r.Warnings = syncer.Run(opts).Warnings
			return r, fmt.Errorf("%s has no skills to import, only agents (%s). %s", harnessName(input.Source), strings.Join(input.Agents, ", "), mdsource.GrokMCPWarning)
		}
		return r, fmt.Errorf("no independent portable definitions to import from %s", f.importFrom)
	}
	// Detect native names even when the file path differs (including inline profiles).
	names := input.Agents
	for _, render := range input.Rendered {
		names = nil
		for _, agent := range render.Agents {
			names = append(names, agent.Name)
		}
	}
	for _, name := range names {
		if !slices.Contains(dest.Agents, name) {
			continue
		}
		owned := false
		if m != nil {
			for _, rec := range m.Imports {
				if rec.Name == name && rec.Into == pref.Source && rec.From == f.importFrom && rec.Output.Kind == "file" {
					owned = true
				}
			}
		}
		if !owned {
			return r, fmt.Errorf("agent %q already exists in %s; refusing to overwrite it", name, pref.Source)
		}
	}
	opts.Revalidate = func() error {
		current, err := state.ReadPreference(dir)
		if err != nil || current != pref {
			return fmt.Errorf("saved default changed; retry import")
		}
		fresh, _, err := collect()
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(input, fresh) {
			return fmt.Errorf("import source changed; retry")
		}
		return nil
	}
	if f.ui != nil && !f.machine {
		opts.Confirm = func(report syncer.Report) error {
			if len(report.Operations) == 0 {
				return nil
			}
			err := f.confirm(report, false, skills, agents)
			if errors.Is(err, prompt.ErrCanceled) {
				return syncer.ErrCanceled
			}
			return err
		}
	}
	r = syncer.Run(opts)
	var hinted hintedError
	if errors.As(importHint(r.Failure, dir, f.root), &hinted) {
		r.Errors = append(r.Errors, hinted.hint)
	}
	if skipped > 0 {
		r.Warnings = append(r.Warnings, fmt.Sprintf("Skipped %d managed or linked definitions", skipped))
	}
	return r, nil
}
