package syncer

import (
	"os"
	"path/filepath"
	"slices"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/legacy"
	"harness-sync/internal/plan"
	"harness-sync/internal/skillcopy"
	"harness-sync/internal/state"
)

// replaced maps each path under a name that the target keeps for itself to the
// path where this run writes the same item instead.
func (b *batch) replaced(target, dir, suffix string) map[string]string {
	renames := b.report.AgentRenames
	if suffix == "" {
		renames = b.report.SkillRenames
	}
	paths := map[string]string{}
	for _, rename := range renames {
		if rename.Target == target && rename.Reason != agentname.OriginalName && filepath.Dir(rename.Destination) == dir {
			paths[filepath.Join(dir, rename.SourceName+suffix)] = rename.Destination
		}
	}
	return paths
}

func (b *batch) blockLiveLink(target, path string) bool {
	if !b.Input.Offline(target) {
		return false
	}
	b.report.Conflicts = append(b.report.Conflicts, plan.IntentConflict{Target: target, Destination: path, Reason: "live skill link cannot be converted into an independent copy"})
	return true
}

// replaceOld removes files that an earlier version of hs wrote under such a
// name. It keeps a file that changed since then, and every file whose
// replacement cannot be written.
func (b *batch) replaceOld(target string, old []state.OwnedEntry, paths map[string]string, actual map[string]plan.ObservedOutput, conflicts []plan.IntentConflict) error {
	blocked := destinations(conflicts)
	var remove []state.OwnedEntry
	for _, entry := range old {
		path := entry.Destination
		now := actual[path]
		switch {
		case !now.Exists:
			delete(b.owned, path)
		case now.Object.Kind == "link" && b.blockLiveLink(target, path):
			continue
		case blocked[paths[path]]:
			b.report.Stale = append(b.report.Stale, path)
		case !state.MatchesOwned(&entry, now.Object):
			b.report.Warnings = append(b.report.Warnings, target+": "+path+" changed since hs wrote it, so hs keeps it. Your source version is now "+filepath.Base(paths[path])+". Remove the old one if you no longer need it.")
		default:
			remove = append(remove, entry)
		}
	}
	preview, err := plan.BuildIntents(nil, remove, actual, true, false)
	if err != nil {
		return err
	}
	b.appendIntents(target, preview)
	return nil
}

// replaceLegacy does the same for verified links of the older Python tool. Only
// the link goes away; the file that it generated stays.
func (b *batch) replaceLegacy(target string, replaced map[string]string, planned map[string]bool, conflicts []plan.IntentConflict) error {
	blocked := destinations(conflicts)
	for path, next := range replaced {
		if _, known := planned[path]; known {
			continue
		}
		to, ok := b.legacy[path]
		if !ok {
			b.warnUnverified(target, path, next)
			continue
		}
		now, err := observe(path, false)
		if err != nil {
			return err
		}
		if now.Object.Kind != "link" || now.Object.Target != to {
			continue
		}
		if _, copySkill := b.copies[next]; copySkill && b.blockLiveLink(target, path) {
			continue
		}
		if blocked[next] {
			b.report.Warnings = append(b.report.Warnings, target+": "+path+" stays, because "+filepath.Base(next)+" cannot be written.")
			continue
		}
		b.observed[path] = now
		b.report.Operations = append(b.report.Operations, plan.Intent{Target: target, Action: "remove", Destination: path, Kind: "link", Precondition: plan.IntentPrecondition{Kind: "link", Identity: now.Object.Identity, Target: to}})
	}
	return nil
}

// warnUnverified names a link into the source that hs has no evidence for. hs
// reads only the link itself and claims nothing. The text has to be true
// whether or not this run writes the new file.
func (b *batch) warnUnverified(target, path, next string) {
	link, err := os.Readlink(path)
	if err != nil || b.owned[path].Identity != "" {
		return // the user's own item, or nothing at all
	}
	if b.Migrate && slices.ContainsFunc(b.legacyEntries, func(e legacy.Entry) bool { return e.Path == path && e.Status != "candidate" }) {
		return // readLegacy already named it
	}
	if !filepath.IsAbs(link) {
		link = filepath.Join(filepath.Dir(path), link)
	}
	if !b.inSource(path, link) {
		return
	}
	hides := ""
	for _, rename := range slices.Concat(b.report.AgentRenames, b.report.SkillRenames) {
		if rename.Destination == next && (rename.Reason == agentname.NativeAgent || rename.Reason == agentname.NativeSkill) {
			hides = " It can hide the `" + rename.SourceName + "` that " + target + " includes."
		}
	}
	b.report.Warnings = append(b.report.Warnings, target+": "+path+" is a link that hs cannot verify, so hs keeps it."+hides+" The new name for your version is "+filepath.Base(next)+". Once hs has written it, remove the link if you no longer need it.")
}

// inSource reports whether a link leads into the source, as written or after
// resolving links. It only decides about a warning, so an error means no.
func (b *batch) inSource(path, link string) bool {
	inside := func(root, to string) bool {
		rel, err := filepath.Rel(key(root), key(to))
		return err == nil && filepath.IsLocal(rel)
	}
	if slices.ContainsFunc(b.Input.Roots, func(root string) bool { return inside(root, link) }) {
		return true
	}
	to, err := plan.ResolvePath(path)
	if err != nil { // the link dangles, so resolve what exists of its target
		to, err = plan.ResolvePath(link)
	}
	return err == nil && slices.ContainsFunc(b.Input.Roots, func(root string) bool {
		root, err := plan.ResolvePath(root)
		return err == nil && inside(root, to)
	})
}

func destinations(conflicts []plan.IntentConflict) map[string]bool {
	paths := map[string]bool{}
	for _, conflict := range conflicts {
		paths[conflict.Destination] = true
	}
	return paths
}

// keepsOldSkill reports whether a skill that hs already wrote stays under its
// old name because it cannot be written under the new one, such as one with an
// unusual name: line. An upgrade must not stop a sync that worked before.
func (b *batch) keepsOldSkill(t inspection.Target, old plan.DesiredOutput, next string) bool {
	if b.owned[old.Destination].Identity == "" && b.legacy[old.Destination] == "" {
		return false
	}
	_, err := skillcopy.Source{Path: old.Value, Name: next}.Digest()
	if err == nil {
		return false
	}
	name := filepath.Base(old.Destination)
	b.report.Warnings = append(b.report.Warnings, t.Name+": skill `"+name+"` keeps its name and can hide the one that "+t.Name+" includes, because hs cannot write it as `"+next+"`: "+err.Error())
	return true
}
