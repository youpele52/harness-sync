package cli

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"

	"harness-sync/internal/inspection"
	"harness-sync/internal/pi"
	"harness-sync/internal/prompt"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

func (f syncFlags) importItems(dir string, pref state.Preference, r syncer.Report) (syncer.Report, error) {
	if f.source != "" || f.status || f.migrate || f.bootstrap || f.prune || f.switchSource || len(f.targets) > 0 || len(f.named) > 0 || f.targetRoot != "" || f.skillRoot != "" {
		return r, fmt.Errorf("--import-from only accepts an independent source and the saved default; no sync, prune or switch options")
	}
	if pref.Source == "" || pref.Source == f.importFrom {
		return r, fmt.Errorf("import needs a different saved default; use hs source set")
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
		err = inspectSelected(&preview{}, f.importFrom, inventoryOptions{SyncInput: &input, StateRoot: dir, Root: f.root, Skip: independent(m, &skipped, true, nil), PreparePi: prepare, Targets: []inspection.Target{{Name: pref.Source, Root: root}}})
		return input, skipped, err
	}
	input, skipped, err := collect()
	if err != nil {
		return r, err
	}
	if !prepare && len(input.Portability.Shared) == 0 {
		return r, fmt.Errorf("configure pi-subagents before importing agents into Pi")
	}
	if len(input.Agents)+len(input.Portability.Shared) == 0 {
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
	opts := syncer.Options{Input: input, DryRun: f.dry, Workers: f.workers, Copy: true, ImportInto: pref.Source, ImportRoots: roots}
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
			err := f.confirm(report, false, len(input.Portability.Shared), len(input.Agents))
			if errors.Is(err, prompt.ErrCanceled) {
				return syncer.ErrCanceled
			}
			return err
		}
	}
	r = syncer.Run(opts)
	if skipped > 0 {
		r.Warnings = append(r.Warnings, fmt.Sprintf("Skipped %d managed or linked definitions", skipped))
	}
	return r, nil
}
