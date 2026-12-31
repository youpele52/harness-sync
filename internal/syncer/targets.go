package syncer

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/model"
	"harness-sync/internal/pi"
	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

// Pi also discovers the shared Codex root. Never write back to that surface.
func skipShared(q inspection.Request, t inspection.Target, skills string) bool {
	return q.Source == "pi" && t.Name == "codex" && len(q.Roots) > 1 && key(skills) == key(q.Roots[1])
}

func (b *batch) target(t inspection.Target) error {
	q := b.Input
	skills, agents, suffix, err := inspection.OutputPaths(t)
	if err != nil {
		return err
	}
	if skipShared(q, t, skills) {
		skills = ""
		b.report.Warnings = append(b.report.Warnings, "Codex skills skipped: shared Pi discovery root; choose a separate --target-skills-root")
	}
	if t.Name == "devin-local" {
		b.report.Warnings = append(b.report.Warnings, "Devin Desktop agent recognition remains unverified")
	}
	if t.Name == "omp" {
		b.report.Warnings = append(b.report.Warnings, inspection.OmpSettingsWarning)
	}
	active := t.Name != "pi" || q.PreparePi
	if t.Name == "pi" {
		if !active {
			b.report.Warnings = append(b.report.Warnings, "Pi agents skipped: extension not verified; use --prepare-pi-agents to write definitions")
		}
		data, exists, err := pi.ReadSettings(t.Root)
		if err != nil {
			return err
		}
		if exists {
			entries, err := pi.SkillEntries(data)
			if err != nil {
				return err
			}
			for _, raw := range entries {
				same, _, err := plan.EquivalentPiSetting(raw, q.Skills)
				if err != nil {
					return err
				}
				if same {
					skills = ""
					b.report.Warnings = append(b.report.Warnings, "Pi already discovers the entire source skills root; settings left unchanged, including exposure of excluded skills")
					break
				}
			}
		}
	}
	if skills != "" {
		links, err := b.skillOutputs(t, skills)
		if err != nil {
			return err
		}
		before := len(b.report.Stale)
		if err = b.group(t.Name, skills, "", links); err != nil {
			return err
		}
		b.warnStale(t, agentname.Skill, "", b.report.Stale[before:])
	}
	if !active {
		return nil
	}
	var profiles []plan.AgentCandidate
	var skipped []string
	found := false
	for _, render := range q.Rendered {
		if render.Target != inspection.Renderer(t.Name) {
			continue
		}
		if found {
			return fmt.Errorf("incomplete rendered agents: rendered twice")
		}
		if err := checkRendered(q.Agents, render); err != nil {
			return err
		}
		found, skipped = true, render.Skipped
		for _, a := range render.Agents {
			source := sourceName(a)
			if b.fromOrigin(t, source, "file") {
				continue
			}
			path := filepath.Join(agents, a.Name+suffix)
			b.sources[path] = source
			if source != a.Name {
				b.report.AgentRenames = append(b.report.AgentRenames, b.rename(t, agentname.Agent, source, a.Name, path))
			}
			if b.ImportInto != "" {
				a.Content, err = editable(a.Content)
				if err != nil {
					return err
				}
			}
			profiles = append(profiles, plan.AgentCandidate{Name: a.Name, Content: []byte(a.Content)})
			for _, w := range a.Warnings {
				b.report.Warnings = append(b.report.Warnings, t.Name+": "+w)
			}
			if t.Name == "copilot" {
				p := filepath.Join(agents, a.Name+".md")
				alt, err := observe(p, false)
				if err != nil {
					return err
				}
				b.observed[p] = alt
				if alt.Exists {
					b.report.Conflicts = append(b.report.Conflicts, plan.IntentConflict{Target: t.Name, Destination: p, Reason: "alternate Copilot profile exists"})
				}
			}
		}
	}
	if !found {
		return fmt.Errorf("incomplete rendered agents")
	}
	files, err := plan.AgentFileIntents(agents, suffix, profiles)
	if err != nil {
		return err
	}
	var wanted []plan.DesiredOutput
	for _, f := range files {
		wanted = append(wanted, f.Desired)
		b.payload[f.Desired.Destination] = f.Content
	}
	if t.Name == "grok" && !q.Offline(t.Name) && len(skipped) > 0 {
		b.report.Warnings = append(b.report.Warnings, mdsource.GrokMCPWarning)
	}
	before := len(b.report.Stale)
	if err := b.group(t.Name, agents, suffix, wanted); err != nil {
		return err
	}
	if err := b.checkKiro(t, agents, wanted); err != nil {
		return err
	}
	reported, err := b.warnSkipped(t, agents, suffix, skipped)
	if err != nil {
		return err
	}
	b.warnStale(t, agentname.Agent, suffix, slices.DeleteFunc(slices.Clone(b.report.Stale[before:]), func(path string) bool { return reported[path] }))
	return nil
}

func (b *batch) group(target, dir, suffix string, wanted []plan.DesiredOutput) error {
	if err := directory(dir, false); err != nil {
		return err
	}
	paths := map[string]bool{}
	for _, d := range wanted {
		if !filepath.IsLocal(filepath.Base(d.Destination)) {
			return fmt.Errorf("invalid native output name %q", d.Destination)
		}
		paths[d.Destination] = d.Kind == "copy"
		if b.Projection != nil || b.Reviewed != nil {
			if b.desired == nil {
				b.desired = map[string]plan.DesiredOutput{}
			}
			b.desired[d.Destination] = d
		}
	}
	if b.ImportInto != "" {
		return b.importGroup(target, suffix, wanted)
	}
	var records, old []state.OwnedEntry
	replaced := b.replaced(target, dir, suffix)
	partial := b.Input.Withheld(target, suffix != "")
	if partial {
		replaced = nil
	}
	for path, e := range b.owned {
		if filepath.Dir(path) != dir {
			continue
		}
		name, ok := strings.CutSuffix(filepath.Base(path), suffix)
		if !ok || !mdsource.ValidName(name) {
			continue
		}
		if suffix != "" && e.Kind != "file" || suffix == "" && e.Kind != "link" && e.Kind != "copy" {
			continue
		}
		if _, requested := paths[path]; !requested {
			if suffix == "" && b.excludedSkill(target, name) {
				continue
			}
			if partial || b.Input.Incomplete() && replaced[path] == "" {
				b.keepUnclear(path)
				continue
			}
		}
		if _, requested := paths[path]; !requested && replaced[path] != "" {
			old = append(old, e)
		} else {
			records = append(records, e)
		}
		paths[path] = e.Kind == "copy"
	}
	actual := map[string]plan.ObservedOutput{}
	for p, copyTree := range paths {
		got, err := observe(p, copyTree)
		if err != nil {
			return err
		}
		actual[p] = got
		b.observed[p] = got
	}
	var desired []plan.DesiredOutput
	for _, d := range wanted {
		path := d.Destination
		item := actual[path].Object
		if d.Kind == "copy" && item.Kind == "link" && b.blockLiveLink(target, path) {
			records = slices.DeleteFunc(records, func(e state.OwnedEntry) bool { return e.Destination == path })
			continue
		}
		if to, ok := b.legacy[path]; ok && b.owned[path].Identity == "" && item.Kind == "link" && item.Target == to && (d.Kind == "file" || d.Kind == "link" && d.Value == to) {
			status := b.legacyStatus[path]
			if b.Migrate {
				b.report.Operations = append(b.report.Operations, plan.Intent{Target: target, Action: "migrate", Destination: path, Kind: d.Kind, Value: d.Value, Precondition: plan.IntentPrecondition{Kind: "link", Identity: item.Identity, Target: to}})
			} else if d.Kind == "file" && status == "changed" {
				b.report.Operations = append(b.report.Operations, plan.Intent{Target: target, Action: "update", Destination: path, Kind: d.Kind, Value: d.Value, Precondition: plan.IntentPrecondition{Kind: "link", Identity: item.Identity, Target: to}})
			}
			continue
		}
		if b.owned[path].Identity == "" && unownedMatches(d, item) {
			continue
		}
		desired = append(desired, d)
	}
	preview, err := plan.BuildIntents(desired, records, actual, b.Input.Prune, b.Switch)
	if err != nil {
		return err
	}
	if partial {
		kind := agentname.Agent
		if suffix == "" {
			kind = agentname.Skill
		}
		preview.Operations = slices.DeleteFunc(preview.Operations, func(op plan.Intent) bool {
			if op.Action != "update" {
				return false
			}
			name := strings.TrimSuffix(filepath.Base(op.Destination), suffix)
			source := b.sources[op.Destination]
			if b.Input.AliasReserved(target, kind, name, source) || b.restoredAlias(op.Kind, name, source) {
				preview.Conflicts = append(preview.Conflicts, plan.IntentConflict{Destination: op.Destination, Reason: inspection.AliasConflict})
				return true
			}
			return false
		})
	}
	if target == "muse" && suffix != "" && (partial || b.incompleteAgents()) {
		// BuildIntents already verified ownership. With a partial source an
		// alias can be reassigned to a new agent while its old author is
		// unreadable. A header can veto that update, never authorize one.
		projection := Projection{Observed: actual}
		preview.Operations = slices.DeleteFunc(preview.Operations, func(op plan.Intent) bool {
			if op.Action != "update" {
				return false
			}
			data, err := projection.ReadBefore(op.Destination)
			if err == nil && mdsource.MuseSourceName(data) == b.sources[op.Destination] {
				return false
			}
			preview.Conflicts = append(preview.Conflicts, plan.IntentConflict{
				Destination: op.Destination,
				Reason:      "Muse agent name may belong to a skipped source; resolve skipped definitions before reusing it",
			})
			return true
		})
	}
	b.appendIntents(target, preview)
	for _, p := range preview.Stale {
		if b.Input.Prune && !actual[p].Exists {
			delete(b.owned, p)
			b.dirty = true
		}
		b.report.Stale = append(b.report.Stale, p)
	}
	if err := b.replaceLegacy(target, replaced, paths, preview.Conflicts); err != nil {
		return err
	}
	return b.replaceOld(target, old, replaced, actual, preview.Conflicts)
}

// Import renames can be reversed at another destination even when that
// destination has no reserved names. Use the same source scope as nameHints.
func (b *batch) restoredAlias(kind, name, source string) bool {
	for _, record := range b.imports {
		if record.Into == b.Input.Source && record.Output.Kind == kind && record.OriginalName == name &&
			record.Name != source && key(filepath.Dir(record.Output.Destination)) == key(b.sourceDir(kind)) {
			return true
		}
	}
	return false
}

// A skipped skill cannot own an agent alias. Other issues include inline
// OpenCode agents, which don't have a path under the agents directory.
func (b *batch) incompleteAgents() bool {
	for _, issue := range b.Input.Issues {
		if !strings.HasPrefix(issue.Path, "skills/") {
			return true
		}
	}
	for _, paths := range [][]string{b.Input.Managed, b.Input.Linked} {
		for _, path := range paths {
			if rel, err := filepath.Rel(b.Input.Skills, path); err != nil || !filepath.IsLocal(rel) {
				return true
			}
		}
	}
	return false
}

func (b *batch) appendIntents(target string, preview plan.IntentPreview) {
	for _, op := range preview.Operations {
		op.Target = target
		// A custom root can be reused by a different harness. Ownership
		// verifies the object, not which harness may replace or prune it.
		if op.Precondition.Kind == "file" && b.ImportInto == "" {
			if err := verifyProfileTarget(op.Destination, op, op.Precondition.ContentSHA256, model.OfflineAdapter(target)); err != nil {
				b.report.Conflicts = append(b.report.Conflicts, plan.IntentConflict{Target: target, Destination: op.Destination, Reason: err.Error()})
				continue
			}
		}
		b.report.Operations = append(b.report.Operations, op)
	}
	for _, c := range preview.Conflicts {
		c.Target = target
		b.report.Conflicts = append(b.report.Conflicts, c)
	}
}

// Matching existing objects remain unclaimed when there is no Go ownership.
func unownedMatches(desired plan.DesiredOutput, existing state.OwnedEntry) bool {
	switch desired.Kind {
	case "link":
		return existing.Kind == "link" && existing.Target == desired.Value
	case "file", "copy":
		return existing.Kind == desired.Kind && existing.ContentSHA256 == desired.Value
	default:
		return false
	}
}
