package cli

import (
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"harness-sync/internal/inspection"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

// Remember the exact advice generated for this invocation. In particular,
// never re-run discovery at display time or trust a command in a warning.
type cleanupScope struct {
	retired, own string
	targets      []inspection.Target
}

const (
	noCleanup   = "No installed targets selected, so nothing was cleaned."
	unsafePrune = "hs --prune with the same options as this run; one of them holds characters that are not safe to print"
)

func (o *output) cleanupAdvice(text string, scope *cleanupScope) (string, string) {
	if !o.tty {
		head, command, _ := strings.Cut(text, syncer.CleanUp)
		return head, command
	}
	if scope == nil || !strings.Contains(text, syncer.CleanUp) {
		return text, ""
	}
	// Match from the end: both directories and quoted arguments may
	// themselves contain the separator.
	for _, command := range []string{scope.retired, scope.own} {
		if command == "" || command == unsafePrune {
			continue
		}
		head, ok := strings.CutSuffix(text, command)
		if !ok {
			continue
		}
		head, ok = strings.CutSuffix(head, syncer.CleanUp)
		if !ok {
			continue
		}
		if command == scope.retired && retiredAdvice(head) || command == scope.own && scope.targetAdvice(head) {
			if !printableCommand(command, runtime.GOOS) {
				return head + syncer.CleanUp + unsafePrune, ""
			}
			return head, command
		}
	}
	return text, ""
}

func retiredAdvice(head string) bool {
	for _, id := range state.RetiredNames() {
		if strings.HasPrefix(head, state.RetiredDisplayName(id)+" is no longer supported, but hs still owns ") {
			return true
		}
	}
	return false
}

func (scope *cleanupScope) targetAdvice(head string) bool {
	if len(scope.targets) == 0 {
		return head == noCleanup
	}
	if strings.HasSuffix(head, " until you clean up.") {
		for _, t := range scope.targets {
			if strings.HasPrefix(head, t.Name+" still loads ") || strings.HasPrefix(head, t.Name+": agent `") && strings.Contains(head, "; an older copy stays at ") {
				return true
			}
		}
	}
	return false
}

// A visibly escaped argument no longer names the original directory. Also
// avoid suggesting commands subject to expansion by Windows shells.
func printableCommand(command, goos string) bool {
	// PowerShell recognizes typographic quotes. A quoted share root
	// ending in a backslash can escape the closing quote in cmd.exe.
	if goos == "windows" && (strings.ContainsAny(command, "%!$`“”„‟") || strings.Contains(command, `\"`)) {
		return false
	}
	return utf8.ValidString(command) && terminalText(command) == command
}

// pruneCommand is empty where a plain hs --prune does the job. Otherwise it
// repeats this run's options, and its folders where no harness is automatic.
// It returns one command for retired folders and one for this run's own
// destinations, which the first need not cover.
func (f syncFlags) pruneCommand(source, saved string, explicit bool, targets []inspection.Target) (retired, own string) {
	if f.cleanup != nil {
		defer func() { *f.cleanup = cleanupScope{retired: retired, own: own, targets: targets} }()
	}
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
		return unsafePrune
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
	if refused := syncer.PruneRefused(input); refused != "" {
		for _, issue := range input.Issues {
			kept = append(kept, issue.Path+": "+issue.Reason)
		}
		return append(kept, noCleanup+refused)
	}
	if command := f.ownedTargets(source, saved, dir, explicit); command != "" {
		if f.cleanup != nil {
			*f.cleanup = cleanupScope{own: command}
		}
		return append(kept, noCleanup+syncer.CleanUp+command)
	}
	return append(kept, noCleanup+" Name each harness you sync to with --target-root-for HARNESS=ABSOLUTE_DIR, not with --target.")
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
