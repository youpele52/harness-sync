package syncer

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/legacy"
	"harness-sync/internal/pi"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
)

type Options struct {
	Revalidate                               func() error
	Input                                    inspection.Request
	DryRun, Copy, Switch, Migrate, Bootstrap bool
	Workers                                  int
	LegacyRoots                              legacy.Roots
}

type Report struct {
	Version    int                   `json:"format_version"`
	Source     string                `json:"source"`
	Targets    []string              `json:"targets"`
	Status     string                `json:"status"`
	Mode       string                `json:"mode"`
	Operations []plan.Intent         `json:"operations"`
	Conflicts  []plan.IntentConflict `json:"conflicts"`
	Stale      []string              `json:"stale"`
	Warnings   []string              `json:"warnings"`
	Completed  []string              `json:"completed"`
	Backup     string                `json:"backup,omitempty"`
	Errors     []string              `json:"errors"`
	Exit       int                   `json:"exit_code"`
}

type batch struct {
	Options
	report   *Report
	manifest state.Manifest
	prior    plan.ObservedOutput
	owned    map[string]state.OwnedEntry
	payload  map[string][]byte
	copies   map[string]string
	legacy   map[string]string
	observed map[string]plan.ObservedOutput
	piRoot   string
	skills   *plan.SkillSnapshot
	dirty    bool
}

func prepare(o Options, r *Report) (*batch, error) {
	q := o.Input
	b := &batch{Options: o, report: r, owned: map[string]state.OwnedEntry{}, payload: map[string][]byte{}, copies: map[string]string{}, legacy: map[string]string{}, observed: map[string]plan.ObservedOutput{}}
	if len(q.Roots) == 0 || !filepath.IsAbs(q.State) || len(q.Targets) == 0 {
		return nil, fmt.Errorf("no usable source or destinations")
	}
	outputs := []string{q.State}
	for _, t := range q.Targets {
		if t.Name == q.Source || inspection.Renderer(t.Name) == "" || !filepath.IsAbs(t.Root) {
			return nil, fmt.Errorf("invalid target %q", t.Name)
		}
		outputs = append(outputs, t.Root)
		if t.Name == "codex" {
			skills, _, _, err := inspection.OutputPaths(t)
			if err != nil {
				return nil, err
			}
			if !skipShared(q, t, skills) {
				outputs = append(outputs, skills)
			}
		}
		if t.Name == "pi" {
			b.piRoot = t.Root
		}
	}
	if err := plan.CheckOverlaps(q.Roots, outputs); err != nil {
		return nil, err
	}
	for _, dir := range outputs {
		if err := directory(dir, false); err != nil {
			return nil, err
		}
	}
	if o.Bootstrap && b.piRoot == "" {
		return nil, fmt.Errorf("bootstrap requires a Pi target")
	}
	if o.Bootstrap {
		if _, err := exec.LookPath("pi"); err != nil && !o.DryRun {
			return nil, fmt.Errorf("Pi CLI is required for --bootstrap")
		}
	}
	if err := b.load(); err != nil {
		return nil, err
	}
	if q.Source == "pi" && q.Prune && pi.InspectExtension(q.Roots[0]).Status != "unverified" {
		return nil, fmt.Errorf("cannot prune while Pi source agents are unverified")
	}
	if len(q.Issues) > 0 && q.Prune {
		return nil, fmt.Errorf("cannot prune with skipped source definitions")
	}
	for _, issue := range q.Issues {
		r.Warnings = append(r.Warnings, issue.Path+": "+issue.Reason)
	}
	for _, ex := range q.Portability.Excluded {
		r.Warnings = append(r.Warnings, "excluded "+ex.Name+": "+ex.Reason)
	}
	snap, err := plan.SnapshotSkills(q.Skills, q.Portability.Shared)
	if err != nil {
		return nil, err
	}
	b.skills = snap
	if o.Migrate {
		if err = b.readLegacy(); err != nil {
			return nil, err
		}
	}
	for _, t := range q.Targets {
		if err := b.target(t); err != nil {
			return nil, fmt.Errorf("%s: %w", t.Name, err)
		}
	}
	sort.Strings(r.Warnings)
	r.Warnings = slices.Compact(r.Warnings)
	sort.Strings(r.Stale)
	sort.Slice(r.Operations, func(i, j int) bool { return r.Operations[i].Destination < r.Operations[j].Destination })
	sort.Slice(r.Conflicts, func(i, j int) bool { return r.Conflicts[i].Destination < r.Conflicts[j].Destination })
	return b, nil
}

func (b *batch) load() error {
	q := b.Input
	var err error
	b.prior, err = observe(filepath.Join(q.State, "manifest.json"), false)
	if err != nil {
		return err
	}
	root, err := securefs.OpenRoot(q.State)
	if err == nil {
		defer root.Close()
		if err = checkPending(root); err != nil {
			return err
		}
		m, err := state.ReadManifest(root)
		if err != nil {
			return err
		}
		if m != nil {
			b.manifest = *m
			for _, e := range m.Entries {
				b.owned[e.Destination] = e
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var sources []state.SourceRoot
	for i, path := range q.Roots {
		if q.Source == "pi" && i > 0 {
			continue
		}
		sr, err := securefs.OpenRoot(path)
		if i > 0 && errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		id, err := securefs.RootIdentity(sr)
		sr.Close()
		if err != nil {
			return err
		}
		sources = append(sources, state.SourceRoot{Path: path, Identity: id})
	}
	transition, err := plan.PreviewSourceTransition(b.manifest.LastAppliedSource, q.Source, b.manifest.LastAppliedRoots, sources)
	if err != nil {
		return err
	}
	if transition.RequiresReviewedPlan {
		if !b.Switch {
			return fmt.Errorf("source changed; inspect first and pass --switch-source to retarget managed outputs")
		}
		b.dirty = true
	}
	for _, entry := range b.owned {
		for _, source := range sources {
			src := source.Path
			rel, err := filepath.Rel(key(src), key(entry.Destination))
			if err == nil && filepath.IsLocal(rel) {
				return fmt.Errorf("previously managed destination inside selected source: %s; use independently authored inputs", entry.Destination)
			}
		}
	}
	b.manifest.LastAppliedSource = q.Source
	b.manifest.LastAppliedRoots = sources
	return nil
}

func (b *batch) readLegacy() error {
	if b.Input.Source != "opencode" {
		return fmt.Errorf("Python migration requires OpenCode")
	}
	report := legacy.Inspect(b.LegacyRoots)
	if len(report.Errors) > 0 {
		return errors.New(strings.Join(report.Errors, "; "))
	}
	valid := map[string]bool{}
	for _, e := range report.Entries {
		if e.Kind == "generated" && (e.Status == "candidate" || e.Status == "changed") {
			valid[e.Path] = true
		}
		if e.Status != "candidate" {
			b.report.Warnings = append(b.report.Warnings, "Python "+e.Status+": "+e.Path+"; "+e.Reason)
		}
	}
	for _, e := range report.Entries {
		if e.Status != "candidate" {
			continue
		}
		switch e.Kind {
		case "agent_link":
			target := filepath.Join(b.LegacyRoots.Source, ".harness-sync", "generated", e.Harness, "agents", filepath.Base(e.Path))
			if valid[target] {
				b.legacy[e.Path] = target
			}
		case "skill_link":
			b.legacy[e.Path] = filepath.Join(b.LegacyRoots.Source, "skills", e.Name)
		}
	}
	return nil
}
