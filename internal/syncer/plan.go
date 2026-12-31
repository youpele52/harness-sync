package syncer

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"

	"harness-sync/internal/inspection"
	"harness-sync/internal/legacy"
	"harness-sync/internal/plan"
	"harness-sync/internal/securefs"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/state"
)

type Options struct {
	Projection, Reviewed                     *Projection
	ExcludedInputs                           map[string]bool
	ImportInto                               string
	ImportRoots                              []string
	Confirm                                  func(Report) error
	Revalidate                               func() error
	Input                                    inspection.Request
	DryRun, Copy, Switch, Migrate, Bootstrap bool
	AllTargets                               bool   // the run is not limited to named harnesses
	PruneCommand                             string // replaces a plain hs --prune where that would not work
	TargetCommand                            string // the same, for files in this run's own destinations
	Workers                                  int
	LegacyRoots                              legacy.Roots
}

// Rename is an agent or skill that needs a different name in one target.
type Rename struct {
	Target      string `json:"target"`
	SourceName  string `json:"source_name"`
	Name        string `json:"name"`
	Reason      string `json:"reason"` // see agentname
	Destination string `json:"destination"`
}

type Report struct {
	FailureCode   string                `json:"-"`
	Failure       error                 `json:"-"`
	SourceChanged bool                  `json:"source_changed,omitempty"`
	Version       int                   `json:"format_version"`
	Source        string                `json:"source"`
	Targets       []string              `json:"targets"`
	Status        string                `json:"status"`
	Mode          string                `json:"mode"`
	Operations    []plan.Intent         `json:"operations"`
	Conflicts     []plan.IntentConflict `json:"conflicts"`
	Stale         []string              `json:"stale"`
	Kept          []string              `json:"kept,omitempty"` // may still be wanted, see keepUnclear
	Warnings      []string              `json:"warnings"`
	Completed     []string              `json:"completed"`
	AgentRenames  []Rename              `json:"agent_renames,omitempty"`
	SkillRenames  []Rename              `json:"skill_renames,omitempty"`
	Backup        string                `json:"backup,omitempty"`
	Errors        []string              `json:"errors"`
	Exit          int                   `json:"exit_code"`
}

type batch struct {
	desired                 map[string]plan.DesiredOutput
	imports, pendingImports map[string]state.ImportRecord
	Options
	report         *Report
	manifest       state.Manifest
	prior          plan.ObservedOutput
	owned          map[string]state.OwnedEntry
	payload        map[string][]byte
	sources        map[string]string // destination -> source name
	copies         map[string]skillcopy.Source
	copyEvidence   map[string]string // receipt and backup hashes used to bind copied skills
	legacy         map[string]string
	legacyStatus   map[string]string
	legacyEvidence map[string]plan.ObservedOutput
	legacyEntries  []legacy.Entry
	observed       map[string]plan.ObservedOutput
	piRoot         string
	leftovers      map[string]bool // old files that already have a warning
	left           []leftFile      // old files in this run's own destinations
	skills         *plan.SkillSnapshot
	dirty          bool
	kiro           *kiroGuard
}

func prepare(o Options, r *Report) (*batch, error) {
	q := o.Input
	registrations, err := BundlePaths(q.State)
	if err != nil {
		return nil, err
	}
	if !o.DryRun && !q.Status {
		prior := o.Revalidate
		o.Revalidate = func() error {
			if err := q.CheckSettings(); err != nil {
				return err
			}
			current, err := BundlePaths(q.State)
			if err != nil || !maps.Equal(current, registrations) {
				return fmt.Errorf("operating skill registrations changed")
			}
			if prior != nil {
				return prior()
			}
			return nil
		}
	}
	b := &batch{imports: map[string]state.ImportRecord{}, pendingImports: map[string]state.ImportRecord{}, Options: o, report: r, owned: map[string]state.OwnedEntry{}, payload: map[string][]byte{}, sources: map[string]string{}, copies: map[string]skillcopy.Source{}, legacy: map[string]string{}, legacyStatus: map[string]string{}, legacyEvidence: map[string]plan.ObservedOutput{}, observed: map[string]plan.ObservedOutput{}, leftovers: map[string]bool{}}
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
	if err := inspection.CheckSharedRoots(q.Source, q.Roots, q.Targets); err != nil {
		return nil, err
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
	if err := b.checkPrune(); err != nil {
		return nil, err
	}
	for _, issue := range q.Issues {
		r.Warnings = append(r.Warnings, issue.Path+": "+issue.Reason)
	}
	if text := q.SkippedCopies(); text != "" {
		r.Warnings = append(r.Warnings, q.Source+": "+text)
	}
	for _, ex := range q.Portability.Excluded {
		r.Warnings = append(r.Warnings, "excluded "+ex.Name+": "+ex.Reason)
	}
	for _, target := range q.Targets {
		r.Warnings = append(r.Warnings, q.RouteWarnings(target.Name)...)
	}
	if err := q.CheckRoutes(); err != nil {
		return nil, err
	}
	snap, err := plan.SnapshotSkills(q.Skills, q.SnapshotNames())
	if err != nil {
		return nil, err
	}
	b.skills = snap
	if o.Migrate || q.Source == "opencode" && o.LegacyRoots.Source != "" {
		if err = b.readLegacy(); err != nil {
			return nil, err
		}
	}
	for _, t := range q.Targets {
		if err := b.target(t); err != nil {
			return nil, fmt.Errorf("%s: %w", t.Name, err)
		}
	}
	b.warnUnclear()
	if err := b.retired(); err != nil {
		return nil, err
	}
	b.checkCopyTargets()
	b.warnLeft()
	if err := b.warnShared(); err != nil {
		return nil, err
	}
	for _, op := range r.Operations {
		for protected := range registrations {
			if key(protected) == key(op.Destination) {
				return nil, fmt.Errorf("registered operating skill protected: %s", op.Destination)
			}
		}
	}
	sort.Strings(r.Warnings)
	r.Warnings = slices.Compact(r.Warnings)
	sort.Strings(r.Stale)
	sort.Strings(r.Kept)
	sort.Slice(r.Operations, func(i, j int) bool { return r.Operations[i].Destination < r.Operations[j].Destination })
	sort.Slice(r.Conflicts, func(i, j int) bool { return r.Conflicts[i].Destination < r.Conflicts[j].Destination })
	for _, renames := range [][]Rename{r.AgentRenames, r.SkillRenames} {
		sort.Slice(renames, func(i, j int) bool {
			a, b := renames[i], renames[j]
			return a.Target < b.Target || a.Target == b.Target && a.SourceName < b.SourceName
		})
	}
	if b.Projection != nil || b.Reviewed != nil {
		if err := b.project(); err != nil {
			return nil, err
		}
	}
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
			for _, receipt := range m.Imports {
				b.imports[receipt.Output.Destination] = receipt
			}
			for _, e := range m.Entries {
				b.owned[e.Destination] = e
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if b.ImportInto != "" {
		return b.beginImport()
	}
	sources, err := sourceRoots(q)
	if err != nil {
		return err
	}
	transition, err := plan.PreviewSourceTransition(b.manifest.LastAppliedSource, q.Source, b.manifest.LastAppliedRoots, sources)
	if err != nil {
		return err
	}
	if transition.RequiresReviewedPlan {
		if !b.Switch && b.Confirm == nil {
			return fmt.Errorf("source changed; inspect first and pass --switch-source to retarget managed outputs")
		}
		b.Switch = true
		b.report.SourceChanged = true
		b.dirty = true
	}
	for _, entry := range b.owned {
		for _, source := range sources {
			src := source.Path
			rel, err := filepath.Rel(key(src), key(entry.Destination))
			if err == nil && filepath.IsLocal(rel) && !b.ExcludedInputs[entry.Destination] {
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
	if b.LegacyRoots.Source == "" {
		if b.Migrate {
			return fmt.Errorf("Python migration requires selected legacy roots")
		}
		return nil
	}
	if len(b.Input.Roots) == 0 || filepath.Clean(b.LegacyRoots.Source) != filepath.Clean(b.Input.Roots[0]) {
		if b.Migrate {
			return fmt.Errorf("Python migration source does not match selected source")
		}
		return nil
	}
	report, evidence, err := b.inspectLegacyEvidence()
	if err != nil {
		if b.Migrate {
			return err
		}
		return nil
	}
	b.legacyEvidence = evidence
	b.legacyEntries = report.Entries
	valid := map[string]string{}
	for _, e := range report.Entries {
		if e.Kind == "generated" && (e.Status == "candidate" || e.Status == "changed") {
			valid[e.Path] = e.Status
		}
		if b.Migrate && e.Status != "candidate" {
			b.report.Warnings = append(b.report.Warnings, "Python "+e.Status+": "+e.Path+"; "+e.Reason)
		}
	}
	for _, e := range report.Entries {
		switch e.Kind {
		case "agent_link":
			target := filepath.Join(b.LegacyRoots.Source, ".harness-sync", "generated", e.Harness, "agents", filepath.Base(e.Path))
			if e.Status == "candidate" && valid[target] != "" {
				b.legacy[e.Path] = target
				b.legacyStatus[e.Path] = valid[target]
			}
		case "skill_link":
			if e.Status == "candidate" {
				b.legacy[e.Path] = filepath.Join(b.LegacyRoots.Source, "skills", e.Name)
				b.legacyStatus[e.Path] = e.Status
			}
		}
	}
	return nil
}
