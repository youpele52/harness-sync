package cli

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"harness-sync/internal/inspection"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

// pruneCommand is empty where a plain hs --prune does the job. Otherwise it
// repeats this run's options, and its folders where no harness is automatic.
// It returns one command for retired folders and one for this run's own
// destinations, which the first need not cover.
func (f syncFlags) pruneCommand(source, saved string, explicit bool, targets []inspection.Target) (retired, own string) {
	// A plain hs --prune would use the saved source, and refuse a different one.
	plain := ""
	if command := f.orUnsafe(f.pruneTargets(source, explicit && source != saved, nil)); command != "hs --prune" {
		plain = command
	}
	if len(f.targets)+len(f.named) == 0 {
		return plain, plain
	}
	full := f.orUnsafe(f.pruneTargets(source, explicit, targets))
	retired, own = full, full
	auto, _, err := syncFlags{root: f.root}.selectTargets(source)
	if err == nil {
		auto = slices.DeleteFunc(auto, func(t inspection.Target) bool { return t.Name == saved })
		if len(auto) > 0 {
			retired = plain
		}
		if !slices.ContainsFunc(targets, func(t inspection.Target) bool { return !slices.Contains(auto, t) }) {
			own = plain
		}
	}
	return retired, own
}

func (f syncFlags) orUnsafe(command string) string {
	if command == "" {
		return "hs --prune with the same options as this run; one of them holds characters that are not safe to print"
	}
	return command
}

func (f syncFlags) pruneTargets(source string, explicit bool, targets []inspection.Target) string {
	args := []string{"hs", "--prune"}
	add := func(name, value string) {
		if value != "" {
			args = append(args, name, value)
		}
	}
	if explicit {
		add("--source", source)
	}
	add("--source-root", f.root)
	add("--state-dir", f.state)
	for _, target := range targets {
		add("--target-root-for", target.Name+"="+target.Root)
		add("--target-skills-root", target.SkillsRoot)
	}
	for i, arg := range args {
		if strings.ContainsFunc(arg, unicode.IsControl) {
			return "" // not safe to print or paste
		}
		args[i] = shellQuote(arg, runtime.GOOS)
	}
	return strings.Join(args, " ")
}

// shellQuote covers POSIX shells, and both cmd and PowerShell on Windows.
func shellQuote(arg, goos string) string {
	safe := func(r rune) bool {
		return r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)) || strings.ContainsRune("-_./:=+", r) || goos == "windows" && r == '\\'
	}
	switch {
	case arg != "" && !strings.ContainsFunc(arg, func(r rune) bool { return !safe(r) }):
		return arg
	case goos != "windows":
		return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
	case strings.ContainsAny(arg, "$`"): // PowerShell expands these in double quotes
		return "'" + strings.ReplaceAll(arg, "'", "''") + "'"
	}
	return `"` + arg + `"`
}

// nothingCleaned explains a --prune run without targets. Where hs owns files in
// a harness's usual folder, it names that harness in a complete command.
func (f syncFlags) nothingCleaned(input inspection.Request, saved, dir string, explicit bool, warnings []string) []string {
	source := input.Source
	var kept []string
	for _, text := range warnings {
		// Naming a harness with --target would leave the old folders alone.
		if !strings.HasPrefix(text, "skipped ") || !strings.HasSuffix(text, "use --target to opt in") {
			kept = append(kept, text)
		}
	}
	const text = "No installed targets selected, so nothing was cleaned."
	if refused := syncer.PruneRefused(input); refused != "" {
		for _, issue := range input.Issues {
			kept = append(kept, issue.Path+": "+issue.Reason)
		}
		return append(kept, text+refused)
	}
	if command := f.ownedTargets(source, saved, dir, explicit); command != "" {
		return append(kept, text+syncer.CleanUp+command)
	}
	return append(kept, text+" Name each harness you sync to with --target-root-for HARNESS=ABSOLUTE_DIR, not with --target.")
}

func (f syncFlags) ownedTargets(source, saved, dir string, explicit bool) string {
	m, err := savedManifest(dir)
	if m == nil || err != nil {
		return ""
	}
	owned := map[string]bool{}
	for _, entry := range m.Entries {
		owned[pathKey(filepath.Dir(entry.Destination))] = true
	}
	var targets []inspection.Target
	for _, item := range discover(nil, desktopDirs).Harnesses {
		target := inspection.Target{Name: item.Name, Root: item.Root}
		skills, agents, _, err := inspection.OutputPaths(target)
		if err == nil && item.Name != source && item.Name != saved && state.Active(item.Name) && item.State == "unverified" && (owned[pathKey(skills)] || owned[pathKey(agents)]) {
			targets = append(targets, target)
		}
	}
	if len(targets) == 0 {
		return ""
	}
	return f.pruneTargets(source, explicit, targets)
}
