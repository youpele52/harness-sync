package syncer

import (
	"cmp"
	"fmt"
	"os"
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
	for _, name := range b.Input.Eligible(t.Name) {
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
		if next := naming.Names[name]; next != "" && (b.Input.Offline(t.Name) || !b.keepsOldSkill(t, d, next)) {
			source.Name, d.Destination = next, filepath.Join(dir, next)
			b.report.SkillRenames = append(b.report.SkillRenames, b.rename(t, agentname.Skill, name, next, d.Destination))
		}
		b.sources[d.Destination] = name
		existing := b.owned[d.Destination]
		if b.Input.Offline(t.Name) || source.Name != "" || existing.Kind == "copy" || ((runtime.GOOS == "windows" || b.Copy) && existing.Kind != "link") {
			hash := b.Input.CopyDigest(t.Name, name)
			if hash == "" {
				hash, err = source.Digest()
				if err != nil {
					return nil, err
				}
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
			b.left = append(b.left, leftFile{t.Name + " still loads " + name, "."})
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

// A skipped agent imported into the source may still load under its original
// name, either in the destination itself or in a folder it also reads.
func (b *batch) skippedNames(name string, target inspection.Target) (names []string, original string) {
	names = []string{name}
	for _, record := range b.imports {
		if record.Into != b.Input.Source || record.Output.Kind != "file" || record.Name != name ||
			key(filepath.Dir(record.Output.Destination)) != key(b.sourceDir("file")) {
			continue
		}
		if record.OriginalName != "" {
			names = append(names, record.OriginalName)
		}
		if matchesOrigin(record, b.Input.Source, b.sourceDir("file"), target, "file") {
			original = cmp.Or(record.OriginalName, name)
		}
	}
	return names, original
}

// Earlier imports are editable. A receipt identifies possible copies, never
// managed outputs or candidates for --prune.
func (b *batch) olderImports(target, dir, suffix, name string) []string {
	var paths []string
	for path, record := range b.imports {
		if record.Into == target && record.From == b.Input.Source && record.Output.Kind == "file" &&
			cmp.Or(record.OriginalName, record.Name) == name && key(record.Root) == key(b.Input.Roots[0]) &&
			key(filepath.Dir(path)) == key(dir) && filepath.Base(path) == record.Name+suffix {
			paths = append(paths, path)
		}
	}
	return paths
}

// warnSkipped names skipped agents and any older copies that remain. Only
// managed files are returned for exclusion from the stale-file warnings.
func (b *batch) warnSkipped(t inspection.Target, dir, suffix string, skipped []string) (map[string]bool, error) {
	renderer, old := inspection.Renderer(t.Name), map[string]bool{}
	for _, name := range skipped {
		if slices.Contains(b.Input.Routes[t.Name].PreservedAgents(), name) {
			continue
		}
		former, _ := b.skippedNames(name, t)
		var paths []string
		for path, entry := range b.owned {
			file, ok := strings.CutSuffix(filepath.Base(path), suffix)
			if !ok || entry.Kind != "file" || filepath.Dir(path) != dir || b.sources[path] != "" {
				continue
			}
			source, _ := b.Input.Names.Source(renderer, agentname.Agent, file)
			if !slices.Contains(former, file) && !slices.Contains(former, source) {
				continue
			}
			if slices.ContainsFunc(b.report.Operations, func(op plan.Intent) bool {
				return op.Action == "remove" && op.Destination == path
			}) {
				continue
			}
			current, observed := b.observed[path]
			if !observed {
				var err error
				current, err = observe(path, false)
				if err != nil {
					return nil, err
				}
			}
			if current.Exists {
				paths, old[path] = append(paths, path), true
			}
		}
		ending := NotSyncedThere
		if b.ImportInto != "" {
			ending = NotImportedThere
		}
		warning := t.Name + ": agent `" + name + "`" + ending
		imported := slices.DeleteFunc(b.olderImports(t.Name, dir, suffix, name), func(path string) bool {
			info, err := os.Lstat(path)
			return err != nil || !info.Mode().IsRegular()
		})
		if len(imported) > 0 {
			sort.Strings(imported)
			b.report.Warnings = append(b.report.Warnings, warning+"; an older copy stays at "+strings.Join(imported, ", ")+" (editable import)")
			if len(paths) == 0 {
				continue
			}
		}
		if len(paths) > 0 {
			sort.Strings(paths)
			if b.Input.Offline(t.Name) {
				b.report.Warnings = append(b.report.Warnings, warning+"; an older copy stays at "+strings.Join(paths, ", "))
			} else {
				b.left = append(b.left, leftFile{warning + "; an older copy stays at " + strings.Join(paths, ", "), ""})
			}
			continue
		}
		b.report.Warnings = append(b.report.Warnings, warning)
	}
	return old, nil
}
