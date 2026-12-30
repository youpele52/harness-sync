package syncer

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/model"
	"harness-sync/internal/plan"
	"harness-sync/internal/skillcopy"
)

// skillOutputs plans a link for each skill, or an owned copy where links are
// unavailable or the target needs another name.
func (b *batch) skillOutputs(t inspection.Target, dir string) ([]plan.DesiredOutput, error) {
	var names []string
	for _, name := range b.Input.Portability.Shared {
		if !b.fromOrigin(t, name, "copy") {
			names = append(names, name)
		}
	}
	links, err := plan.SkillLinkIntents(b.Input.Skills, dir, names)
	if err != nil {
		return nil, err
	}
	naming := b.Input.SkillNames[inspection.Renderer(t.Name)]
	for i, d := range links {
		source, name := skillcopy.Source{Path: d.Value}, filepath.Base(d.Value)
		if next := naming.Names[name]; next != "" {
			source.Name, d.Destination = next, filepath.Join(dir, next)
			b.report.SkillRenames = append(b.report.SkillRenames, b.rename(t, agentname.Skill, name, next, d.Destination))
		}
		b.sources[d.Destination] = name
		existing := b.owned[d.Destination]
		if source.Name != "" || existing.Kind == "copy" || ((runtime.GOOS == "windows" || b.Copy) && existing.Kind != "link") {
			hash, err := source.Digest()
			if err != nil {
				return nil, err
			}
			b.copies[d.Destination] = source
			d.Kind, d.Value = "copy", hash
		}
		links[i] = d
	}
	for _, warning := range naming.Warnings {
		b.report.Warnings = append(b.report.Warnings, t.Name+": "+warning)
	}
	return links, nil
}

func (b *batch) rename(t inspection.Target, kind agentname.Kind, source, name, path string) Rename {
	reason := b.Input.Names.Reason(inspection.Renderer(t.Name), kind, source)
	if reason == "" {
		reason = agentname.OriginalName
	}
	return Rename{Target: t.Name, SourceName: source, Name: name, Reason: reason, Destination: path}
}

// excludedSkill reports whether an owned folder belongs to a skill that is only
// excluded for now. A renamed folder is matched by its source name.
func (b *batch) excludedSkill(target, folder string) bool {
	renderer := inspection.Renderer(target)
	source, _ := b.Input.Names.Source(renderer, agentname.Skill, folder)
	for _, item := range b.Input.Portability.Excluded {
		if item.Name == folder || item.Name == source || b.Input.SkillNames[renderer].Names[item.Name] == folder {
			return true
		}
	}
	return false
}

// warnStale names old files that hide or duplicate the target's own item.
func (b *batch) warnStale(t inspection.Target, kind agentname.Kind, suffix string, paths []string) {
	if b.Input.Prune {
		return
	}
	renderer := inspection.Renderer(t.Name)
	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), suffix)
		_, renamed := b.Input.Names.Source(renderer, kind, name)
		if b.observed[path].Exists && (renamed || b.Input.Names.Reason(renderer, kind, name) != "") {
			b.report.Warnings = append(b.report.Warnings, fmt.Sprintf("%s still loads %s until you run hs --prune.", t.Name, name))
		}
	}
}

// checkRendered requires every source agent to be either rendered or skipped
// on purpose, exactly once.
func checkRendered(agents []string, render model.RenderedTarget) error {
	seen := map[string]bool{}
	add := func(name string) error {
		if seen[name] {
			return fmt.Errorf("incomplete rendered agents: %q appears twice", name)
		}
		if !slices.Contains(agents, name) {
			return fmt.Errorf("incomplete rendered agents: %q is not in the source", name)
		}
		seen[name] = true
		return nil
	}
	for _, agent := range render.Agents {
		if err := add(sourceName(agent)); err != nil {
			return err
		}
	}
	for _, name := range render.Skipped {
		if err := add(name); err != nil {
			return err
		}
	}
	for _, name := range agents {
		if !seen[name] {
			return fmt.Errorf("incomplete rendered agents: %q is missing", name)
		}
	}
	return nil
}

func sourceName(agent model.RenderedAgent) string {
	if agent.SourceName != "" {
		return agent.SourceName
	}
	return agent.Name
}

// warnSkipped names every agent that the target cannot take, and any older
// file that hs still owns for it there. It returns those files.
func (b *batch) warnSkipped(t inspection.Target, dir, suffix string, skipped []string) (map[string]bool, error) {
	renderer, old := inspection.Renderer(t.Name), map[string]bool{}
	for _, name := range skipped {
		former := map[string]bool{name: true}
		for _, record := range b.imports {
			if record.Into == b.Input.Source && record.Output.Kind == "file" && record.Name == name && record.OriginalName != "" {
				former[record.OriginalName] = true
			}
		}
		var paths []string
		for path, entry := range b.owned {
			file, ok := strings.CutSuffix(filepath.Base(path), suffix)
			if !ok || entry.Kind != "file" || filepath.Dir(path) != dir || b.sources[path] != "" {
				continue
			}
			source, _ := b.Input.Names.Source(renderer, agentname.Agent, file)
			if !former[file] && !former[source] {
				continue
			}
			current, err := observe(path, false)
			if err != nil {
				return nil, err
			}
			if current.Exists {
				paths, old[path] = append(paths, path), true
			}
		}
		warning := fmt.Sprintf("%s: agent `%s` is not synced there", t.Name, name)
		if len(paths) > 0 && !b.Input.Prune {
			sort.Strings(paths)
			warning += "; an older copy stays at " + strings.Join(paths, ", ") + " until you run hs --prune"
		}
		b.report.Warnings = append(b.report.Warnings, warning)
	}
	return old, nil
}
