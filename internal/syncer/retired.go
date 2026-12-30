package syncer

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/markdown"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/plan"
	"harness-sync/internal/state"
)

// retiredFolder is one place that hs used to write for a retired harness.
type retiredFolder struct{ harness, path, suffix string }

// retiredRoots lists every folder that a retired harness may have used.
func retiredRoots(harness, home string) []string {
	switch harness {
	case "cursor":
		return []string{filepath.Join(home, ".cursor")}
	case "gemini":
		// Antigravity's own folder is ~/.gemini/config, which is not listed here.
		roots := []string{filepath.Join(home, ".gemini")}
		// Join cleans the path, so the same folder is never listed twice.
		if base := os.Getenv("GEMINI_CLI_HOME"); filepath.IsAbs(base) && key(filepath.Join(base, ".gemini")) != key(roots[0]) {
			roots = append(roots, filepath.Join(base, ".gemini"))
		}
		return roots
	}
	return nil
}

func retiredFolders(harness, root string) []retiredFolder {
	return []retiredFolder{{harness, filepath.Join(root, "skills"), ""}, {harness, filepath.Join(root, "agents"), ".md"}}
}

// loadsInstead warns that a leftover can hide what hs writes now.
func (b *batch) loadsInstead(folder retiredFolder) string {
	home, err := os.UserHomeDir()
	if err != nil || folder.harness != "gemini" || key(filepath.Dir(folder.path)) != key(filepath.Join(home, ".gemini")) {
		return ""
	}
	if !slices.ContainsFunc(b.Input.Targets, func(t inspection.Target) bool { return t.Name == "antigravity" }) {
		return ""
	}
	return " Antigravity reads that folder too, and files there can take priority over the new ones."
}

// retired cleans up files that hs wrote for harnesses it no longer supports.
// It never adds their folders to the targets, and never blocks the sync.
func (b *batch) retired() error {
	if b.ImportInto != "" || len(b.owned) == 0 {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	for _, harness := range state.RetiredNames() {
		for _, root := range retiredRoots(harness, home) {
			if err := b.retiredRoot(retiredFolders(harness, root)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *batch) retiredRoot(folders []retiredFolder) error {
	other, path := b.otherOwner(folders)
	for _, folder := range folders {
		entries := b.retiredEntries(folder)
		if len(entries) == 0 || b.inUse(folder.path) {
			continue
		}
		if other != "" {
			if b.Input.Prune && b.AllTargets {
				b.report.Warnings = append(b.report.Warnings, fmt.Sprintf("kept %s: %s was written for %s, so the folder may still be in use", folder.path, path, other))
			}
			continue
		}
		if err := b.pruneRetired(folder, entries); err != nil {
			return err
		}
	}
	return nil
}

// retiredEntries uses the same rules as group.
func (b *batch) retiredEntries(folder retiredFolder) []state.OwnedEntry {
	var entries []state.OwnedEntry
	for path, entry := range b.owned {
		name, ok := strings.CutSuffix(filepath.Base(path), folder.suffix)
		if filepath.Dir(path) != folder.path || !ok || !mdsource.ValidName(name) {
			continue
		}
		if folder.suffix != "" && entry.Kind == "file" || folder.suffix == "" && (entry.Kind == "link" || entry.Kind == "copy") {
			entries = append(entries, entry)
		}
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Destination < entries[j].Destination })
	return entries
}

// inUse reports whether this run reads or writes the folder, also through a
// link. A path that cannot be resolved is left to the checks in pruneRetired.
func (b *batch) inUse(folder string) bool {
	used := append(slices.Clone(b.Input.Roots), b.Input.Skills)
	for _, target := range b.Input.Targets {
		skills, _, _, err := inspection.OutputPaths(target)
		if err != nil {
			return true
		}
		used = append(used, target.Root, skills)
	}
	resolved, err := plan.ResolvePath(folder)
	if err != nil {
		return false
	}
	for _, path := range used {
		other, err := plan.ResolvePath(path)
		if err != nil || plan.CheckOverlap(resolved, []string{other}) != nil {
			return true
		}
	}
	return false
}

// otherOwner finds an agent file that hs wrote there for another harness, in
// an earlier run with a custom root. Links to skills say nothing about that.
// It checks every owned file, because other harnesses use other file names. A
// name that the retired harness never had is enough, even without a marker.
func (b *batch) otherOwner(folders []retiredFolder) (harness, path string) {
	for _, folder := range folders {
		if folder.suffix == "" {
			continue
		}
		var usual []string
		for _, entry := range b.retiredEntries(folder) {
			usual = append(usual, entry.Destination)
		}
		readable := directory(folder.path, false) == nil
		for _, path := range slices.Sorted(maps.Keys(b.owned)) {
			if filepath.Dir(path) != folder.path || b.owned[path].Kind != "file" {
				continue
			}
			target := ""
			if readable {
				if data, err := readFile(path); err == nil {
					target = markdown.MarkerTarget(data)
				}
			}
			if target != "" && target != folder.harness {
				return target, path
			}
			if !slices.Contains(usual, path) {
				return "another harness", path
			}
		}
	}
	return "", ""
}

func (b *batch) pruneRetired(folder retiredFolder, entries []state.OwnedEntry) error {
	name := state.RetiredDisplayName(folder.harness)
	warn := func(format string, args ...any) {
		b.report.Warnings = append(b.report.Warnings, fmt.Sprintf(format, args...))
	}
	if err := directory(folder.path, false); err != nil {
		warn("kept old %s files in %s: %v", name, folder.path, err)
		return nil
	}
	var records []state.OwnedEntry
	actual := map[string]plan.ObservedOutput{}
	unchanged, changed := 0, 0
	for _, entry := range entries {
		path := entry.Destination
		b.leftovers[key(path)] = true
		current, err := observe(path, entry.Kind == "copy")
		if err == nil && !current.Exists {
			records, actual[path] = append(records, entry), current
			continue
		}
		// A changed file would be a conflict and stop every sync.
		if err != nil || !state.MatchesOwned(&entry, current.Object) {
			changed++
			if b.Input.Prune && b.AllTargets {
				warn("kept old %s file %s: it changed after hs wrote it.%s", name, path, b.loadsInstead(folder))
			}
			continue
		}
		unchanged++
		records, actual[path] = append(records, entry), current
	}
	if !b.Input.Prune || !b.AllTargets {
		command := "hs --prune"
		if b.Input.Prune {
			command = "hs --prune without --target"
		}
		if unchanged > 0 {
			text := fmt.Sprintf("%s is no longer supported, but hs still owns %s in %s.", name, count(unchanged), folder.path)
			if refused := b.pruneRefused(); refused != "" {
				warn("%s%s%s", text, b.loadsInstead(folder), refused)
			} else if b.PruneCommand != "" {
				warn("%s%s%s%s", text, b.loadsInstead(folder), CleanUp, b.PruneCommand)
			} else {
				warn("%s Run %s to clean up.%s", text, command, b.loadsInstead(folder))
			}
		}
		// Pruning keeps these, so advice to prune would repeat forever.
		if changed > 0 {
			warn("%s is no longer supported. hs keeps its changed files (%s in %s); delete them yourself if you no longer need them.%s", name, count(changed), folder.path, b.loadsInstead(folder))
		}
		return nil
	}
	preview, err := plan.BuildIntents(nil, records, actual, true, false)
	if err != nil {
		return err
	}
	b.appendIntents(folder.harness, preview)
	for path, current := range actual {
		b.observed[path] = current
		if !current.Exists {
			delete(b.owned, path)
			b.dirty = true
		}
	}
	b.report.Stale = append(b.report.Stale, preview.Stale...)
	return nil
}

func count(items int) string {
	if items == 1 {
		return "1 item"
	}
	return fmt.Sprintf("%d items", items)
}

// CleanUp comes before a complete command, which always ends the warning.
const CleanUp = " To clean up, run: "
