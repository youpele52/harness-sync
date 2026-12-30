package syncer

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/pi"
	"harness-sync/internal/plan"
	"harness-sync/internal/skillcopy"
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
	if t.Name == "cursor" {
		b.report.Warnings = append(b.report.Warnings, "Cursor CLI ignores user agents; these profiles target the editor")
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
		var names []string
		for _, name := range q.Portability.Shared {
			if !b.fromOrigin(t, name, "copy") {
				names = append(names, name)
			}
		}
		links, err := plan.SkillLinkIntents(q.Skills, skills, names)
		if err != nil {
			return err
		}
		for i, d := range links {
			existing := b.owned[d.Destination]
			if existing.Kind == "copy" || ((runtime.GOOS == "windows" || b.Copy) && existing.Kind != "link") {
				hash, err := skillcopy.Digest(d.Value)
				if err != nil {
					return err
				}
				b.copies[d.Destination] = d.Value
				links[i].Kind, links[i].Value = "copy", hash
			}
		}
		if err = b.group(t.Name, skills, "", links); err != nil {
			return err
		}
	}
	if !active {
		return nil
	}
	var profiles []plan.AgentCandidate
	seen := 0
	found := false
	for _, render := range q.Rendered {
		if render.Target != inspection.Renderer(t.Name) {
			continue
		}
		found = true
		for _, a := range render.Agents {
			seen++
			source := a.SourceName
			if source == "" {
				source = a.Name
			}
			if b.fromOrigin(t, source, "file") {
				continue
			}
			path := filepath.Join(agents, a.Name+suffix)
			b.sources[path] = source
			if source != a.Name {
				reason := agentname.Reason(render.Target, source)
				if reason == "" {
					reason = agentname.OriginalName
				}
				b.report.AgentRenames = append(b.report.AgentRenames, AgentRename{Target: t.Name, SourceName: source, Name: a.Name, Reason: reason, Destination: path})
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
	if !found || seen != len(q.Agents) {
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
	before := len(b.report.Stale)
	if err := b.group(t.Name, agents, suffix, wanted); err != nil {
		return err
	}
	if b.Input.Prune {
		return nil
	}
	for _, path := range b.report.Stale[before:] {
		name := strings.TrimSuffix(filepath.Base(path), suffix)
		renderer := inspection.Renderer(t.Name)
		if _, renamed := agentname.Source(renderer, name); b.observed[path].Exists && (renamed || agentname.Reason(renderer, name) != "") {
			b.report.Warnings = append(b.report.Warnings, fmt.Sprintf("%s still loads %s until you run hs --prune.", t.Name, name))
		}
	}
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
	var records []state.OwnedEntry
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
		if suffix == "" && excludedSkill(name, b.Input) {
			continue
		}
		if _, requested := paths[path]; !requested && len(b.Input.Issues) > 0 {
			continue
		}
		records = append(records, e)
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
	b.appendIntents(target, preview)
	for _, p := range preview.Stale {
		if b.Input.Prune && !actual[p].Exists {
			delete(b.owned, p)
			b.dirty = true
		}
		b.report.Stale = append(b.report.Stale, p)
	}
	return nil
}

func (b *batch) appendIntents(target string, preview plan.IntentPreview) {
	for _, op := range preview.Operations {
		op.Target = target
		b.report.Operations = append(b.report.Operations, op)
	}
	for _, c := range preview.Conflicts {
		c.Target = target
		b.report.Conflicts = append(b.report.Conflicts, c)
	}
}

func excludedSkill(name string, q inspection.Request) bool {
	for _, item := range q.Portability.Excluded {
		if item.Name == name {
			return true
		}
	}
	return false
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
