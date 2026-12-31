package cli

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/model"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/syncer"
)

// nameTable is nil, which means the built-in names. Only tests replace it.
var nameTable agentname.Table

// itemHints are keyed by render target.
type itemHints struct{ agents, skills map[string]agentname.Hints }

func (h itemHints) reserveMuseAgents(names []string) {
	if len(names) != 0 {
		hint := h.agents["muse"]
		hint.Occupied = names
		h.agents["muse"] = hint
	}
}

// nameHints reads import receipts so an import rename stays in the harness
// that needed it, and an item's original is never renamed next to itself.
func nameHints(stateRoot, source, root, skills string, targets []targetSpec, renderers []string) (itemHints, error) {
	hints := itemHints{map[string]agentname.Hints{}, map[string]agentname.Hints{}}
	needed := nameTable.Has(inspection.Renderer(source))
	for _, target := range targets {
		needed = needed || nameTable.Has(inspection.Renderer(target.Name))
	}
	if !needed || stateRoot == "" {
		return hints, nil
	}
	m, err := savedManifest(stateRoot)
	if m == nil || err != nil {
		return hints, err
	}
	agents, copies := map[string]string{}, map[string]string{}
	agentDir := filepath.Join(root, model.AgentDir(source))
	for _, record := range m.Imports {
		if record.Into != source || record.OriginalName == "" {
			continue
		}
		dir := pathKey(filepath.Dir(record.Output.Destination))
		if record.Output.Kind == "file" && dir == pathKey(agentDir) {
			agents[record.Name] = record.OriginalName
		} else if record.Output.Kind == "copy" && dir == pathKey(skills) {
			copies[record.Name] = record.OriginalName
		}
	}
	for _, renderer := range renderers {
		hints.agents[renderer] = agentname.Hints{Original: agents}
	}
	for _, target := range targets {
		output, _, _, err := inspection.OutputPaths(target)
		if err != nil {
			return hints, err
		}
		// A copy cannot replace an older link, so a renamed skill avoids it.
		var links []string
		for _, entry := range m.Entries {
			if entry.Kind == "link" && pathKey(filepath.Dir(entry.Destination)) == pathKey(output) {
				links = append(links, filepath.Base(entry.Destination))
			}
		}
		renderer := inspection.Renderer(target.Name)
		hints.agents[renderer] = agentname.Hints{Original: agents, Keep: syncer.PreservedOrigins(m.Imports, source, agentDir, target, "file")}
		hints.skills[renderer] = agentname.Hints{Original: copies, Keep: syncer.PreservedOrigins(m.Imports, source, skills, target, "copy"), Occupied: links}
	}
	return hints, nil
}

// skillNames returns nil when no target needs another skill name.
func skillNames(q inspection.Request, hints map[string]agentname.Hints, skills, agents map[string]string) map[string]inspection.SkillNaming {
	// Excluded skills keep their name, so their older copies stay recognizable.
	names := slices.Clone(q.Portability.Shared)
	for _, item := range q.Portability.Excluded {
		names = append(names, item.Name)
	}
	var skipped []string
	for _, issue := range q.Issues {
		if rest, ok := strings.CutPrefix(issue.Path, "skills/"); ok {
			name, _, _ := strings.Cut(rest, "/")
			skipped = append(skipped, name)
		}
	}
	var result map[string]inspection.SkillNaming
	for _, target := range q.Targets {
		renderer := inspection.Renderer(target.Name)
		hint := hints[renderer]
		hint.Occupied = append(slices.Clone(hint.Occupied), skipped...)
		changed := q.Names.Assign(renderer, agentname.Skill, names, hint)
		if len(changed) == 0 {
			continue
		}
		naming := inspection.SkillNaming{Names: changed}
		warn := func(text string) {
			if text != "" {
				naming.Warnings = append(naming.Warnings, text)
			}
		}
		for _, name := range q.Portability.Shared {
			if hint.Keep[name] && changed[name] == "" {
				continue
			}
			warn(agentname.SkillMentionWarning(agentname.Skill, name, changed, skills[name]))
			if changed[name] != "" && strings.Contains(skills[name], "../") {
				warn("skill `" + name + "` refers to a file outside its folder with `../`; its renamed copy may not find it")
			}
		}
		for _, name := range q.Agents {
			warn(agentname.SkillMentionWarning(agentname.Agent, name, changed, agents[name]))
		}
		if result == nil {
			result = map[string]inspection.SkillNaming{}
		}
		result[renderer] = naming
	}
	return result
}

func documentTexts(docs mdsource.Inventory) (skills, agents map[string]string) {
	skills, agents = map[string]string{}, map[string]string{}
	add := func(texts map[string]string, name string, metadata map[string]any, body string) {
		description, _ := metadata["description"].(string)
		texts[name] = description + "\n" + body
	}
	for _, skill := range docs.SkillDocuments {
		add(skills, skill.Name, skill.Metadata, skill.Body)
	}
	for _, agent := range docs.AgentDocuments {
		add(agents, agent.Name, agent.Metadata, agent.Body)
	}
	return skills, agents
}

// validateSkillNames also proves that each renamed copy can be written.
func (d *diagnostic) validateSkillNames(q inspection.Request, warn func(harness, name, text string)) {
	for _, renderer := range slices.Sorted(maps.Keys(q.SkillNames)) {
		naming := q.SkillNames[renderer]
		for _, name := range q.Eligible(renderer) {
			next := naming.Names[name]
			if next == "" {
				continue
			}
			source := skillcopy.Source{Path: filepath.Join(q.Skills, name), Name: next}
			if _, err := source.Digest(); err != nil {
				d.problem("assets", err.Error(), "Use a simple name: line, and no links inside the skill.")
			}
			text := renameText(q.Names.Reason(renderer, agentname.Skill, name), renderer, name, next)
			d.Issues = append(d.Issues, finding{Code: "renamed_skill", Severity: "info", Harness: renderer, Item: name, Message: text})
		}
		for _, text := range naming.Warnings {
			warn(renderer, "", text)
		}
	}
}
