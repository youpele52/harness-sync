package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"harness-sync/internal/inspection"
	"harness-sync/internal/markdown"
	"harness-sync/internal/mdsource"
	"harness-sync/internal/model"
	"harness-sync/internal/prompt"
	"harness-sync/internal/securefs"
	"harness-sync/internal/state"
	"harness-sync/internal/syncer"
)

var displayNames = map[string]string{"opencode": "OpenCode", "claude-code": "Claude Code", "codex": "Codex", "pi": "Pi", "antigravity": "Antigravity", "muse": "Muse Code", "copilot": "GitHub Copilot CLI", "grok": "Grok Build", "devin-local": "Devin Local", "omp": "Oh My Pi (omp)", "droid": "Factory Droid", "kiro": "Kiro CLI V3"}

type sourceOption struct {
	name                    string
	skills, agents, skipped int
	reason                  string
}

func savedManifest(dir string) (*state.Manifest, error) {
	root, err := securefs.OpenRoot(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return state.ReadManifest(root)
}

func pathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.ToLower(path)
	}
	return path
}

// Only import independently authored definitions. Never follow a managed link
// or treat a Windows skill copy as newly authored just because it is a directory.
func independent(m *state.Manifest, skipped *int, importing bool, excluded map[string]bool) mdsource.SkipManaged {
	return skipManaged(m, importing, func(path string, _ bool) {
		(*skipped)++
		if excluded != nil {
			excluded[path] = true
		}
	})
}

// skipManaged reports every path it skips, and whether hs recorded that path
// as its own output. A marker or a link alone does not prove that.
func skipManaged(m *state.Manifest, importing bool, skip func(path string, recorded bool)) mdsource.SkipManaged {
	managed := map[string]bool{}
	if m != nil {
		for _, e := range m.Entries {
			managed[pathKey(e.Destination)] = true
		}
		if importing {
			for _, e := range m.Imports {
				managed[pathKey(e.Output.Destination)] = true
			}
		}
	}
	return func(root, rel string, entry fs.DirEntry, data []byte) bool {
		path := filepath.Join(root, filepath.FromSlash(rel))
		recorded := managed[pathKey(path)]
		if entry.Type()&os.ModeSymlink != 0 || recorded || data != nil && markdown.GeneratedMarker(data) {
			skip(path, recorded)
			return true
		}
		return false
	}
}

func scanChoices(dir, current string, importing bool) ([]sourceOption, error) {
	manifest, err := savedManifest(dir)
	if err != nil {
		return nil, err
	}
	found := discover(nil, desktopDirs)
	if len(found.Errors) > 0 {
		return nil, errors.New(strings.Join(found.Errors, "; "))
	}
	var list []sourceOption
	for _, d := range found.Harnesses {
		if d.Name == current && importing {
			continue
		}
		if d.State == "not_found_in_checked_locations" && d.Name != current {
			continue
		}
		option := sourceOption{name: d.Name}
		var q inspection.Request
		skipped := 0
		err := inspectSelected(&preview{}, d.Name, inventoryOptions{StateRoot: dir, SyncInput: &q, Skip: independent(manifest, &skipped, importing, nil)})
		option.skills, option.agents = q.Counts()
		switch {
		case err != nil:
			option.reason = "invalid or unreadable"
		case skipped > 0 && option.skills+option.agents == 0:
			option.reason = "managed or linked"
		case option.skills+option.agents == 0:
			option.reason = "empty or unsupported"
		}
		option.skipped = skipped
		list = append(list, option)
	}
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if (a.reason == "") != (b.reason == "") {
			return a.reason == ""
		}
		return a.skills+a.agents > b.skills+b.agents
	})
	return list, nil
}

func (item sourceOption) choice(current string, width int) prompt.Choice {
	name := harnessName(item.name)
	detail := fmt.Sprintf("%-10s  %s", countLabel(item.skills, "skill"), countLabel(item.agents, "agent"))
	if item.reason != "" {
		detail = "Unavailable: " + item.reason
	} else if item.skipped > 0 {
		detail = fmt.Sprintf("%-22s  %d skipped", detail, item.skipped)
	}
	if item.name == current {
		detail += "  (default)"
	}
	label := fmt.Sprintf("%-20s  %s", name, detail)
	if len(label)+6 >= width {
		label = name + "  " + strings.Join(strings.Fields(detail), " ")
	}
	return prompt.Choice{Label: label, Disabled: item.reason != ""}
}

func pickSource(ui prompt.UI, out io.Writer, dir, current string, importing bool) (string, error) {
	list, err := scanChoices(dir, current, importing)
	if err != nil {
		return "", err
	}
	initial := -1
	o := newOutput(out)
	var choices []prompt.Choice
	for i, item := range list {
		choice := item.choice(current, o.width)
		if !choice.Disabled && (item.name == current || initial < 0 && !model.OfflineAdapter(item.name)) {
			initial = i
		}
		choices = append(choices, choice)
	}
	// A bare Enter must not select an offline adapter on first use or import.
	if initial < 0 {
		for _, choice := range choices {
			if !choice.Disabled {
				initial = len(choices)
				choices = append(choices, prompt.Choice{Label: "Cancel"})
				break
			}
		}
	}
	if initial < 0 {
		if o.rich {
			o.heading("Source", "No eligible choices", warning)
		}
		for _, item := range choices {
			o.line("  %s", item.Label)
		}
		if err := o.flush(out); err != nil {
			return "", err
		}
		return "", fmt.Errorf("no eligible source with independent definitions found; check hs detect or use --source HARNESS --source-root DIR")
	}
	if !importing && current == "" {
		o.styled(info, "Your default source will also be used for assistance unless overridden.")
		if err := o.flush(out); err != nil {
			return "", err
		}
	}
	title := "Where do you maintain your skills and subagents?"
	if importing {
		title = "Import independent items into " + displayNames[current] + " from:"
	}
	idx, err := ui.Choose(title, choices, initial)
	if err != nil {
		return "", err
	}
	if idx == len(list) && idx < len(choices) {
		return "", prompt.ErrCanceled
	}
	if idx < 0 || idx >= len(list) || choices[idx].Disabled {
		return "", fmt.Errorf("invalid source selection")
	}
	return list[idx].name, nil
}

func (f *syncFlags) choose(dir string, pref state.Preference) (bool, error) {
	if f.source != "" || f.importFrom != "" || f.ui == nil || f.status || f.machine {
		return false, nil
	}
	if activeSource(pref) == "" {
		if f.root != "" {
			return false, fmt.Errorf("specify --source HARNESS with a custom --source-root on first use")
		}
		if err := state.RetiredError(pref.Source); err != nil {
			message(f.out, warning, err)
		}
		choice, err := pickSource(f.ui, f.out, dir, "", false)
		if err != nil {
			return false, err
		}
		f.source = choice
		f.switchSource = true
		return true, nil
	}
	if f.root != "" || f.migrate || f.bootstrap || f.prune || f.switchSource {
		return false, nil
	}
	choices := []prompt.Choice{{Label: "Sync from " + displayNames[pref.Source] + " (default)"}, {Label: "Use another source once"}}
	if len(f.targets) == 0 && len(f.named) == 0 && f.targetRoot == "" && f.skillRoot == "" && !f.prepare && !f.copy {
		choices = append(choices, prompt.Choice{Label: "Import new or updated items into " + displayNames[pref.Source]})
	}
	changeIndex := len(choices)
	if !f.dry {
		choices = append(choices, prompt.Choice{Label: "Change my default source"})
	}
	idx, err := f.ui.Choose("What would you like to do?", choices, 0)
	if err != nil {
		return false, err
	}
	if idx == 0 {
		return false, nil
	}
	importing := idx == 2 && idx != changeIndex
	selected, err := pickSource(f.ui, f.out, dir, pref.Source, importing)
	if err != nil {
		return false, err
	}
	if importing {
		f.importFrom = selected
	} else {
		f.source = selected
		f.switchSource = true
	}
	return idx == changeIndex, nil
}

func (o *output) confirmationHeading(source string, skills, agents int) {
	title := "Source: " + harnessName(source)
	counts := countLabel(skills, "portable skill") + ", " + countLabel(agents, "agent")
	if o.rich {
		o.heading(title, counts, info)
	} else {
		o.line("%s (%s)", title, counts)
	}
}

func (f syncFlags) confirm(r syncer.Report, first bool, skills, agents int) error {
	if f.ui == nil || f.machine || f.status || f.dry {
		return nil
	}
	o := newOutput(f.out)
	o.confirmationHeading(r.Source, skills, agents)
	if f.importFrom != "" {
		r.Mode = "import"
	}
	o.changes(r, f.verbose)
	o.reportNotes(r, f)
	if err := o.flush(f.out); err != nil {
		return err
	}
	question := "Continue with synchronization?"
	if r.SourceChanged {
		question = "Switch managed outputs to " + displayNames[r.Source] + " for this sync?"
	}
	if first {
		question = "Save " + displayNames[r.Source] + " as your default and continue?"
		if len(r.Targets) == 0 {
			question = "No targets found. Save this default without syncing?"
		}
	}
	if f.importFrom != "" {
		question = "Copy these items into your default?"
	}
	yes, err := f.ui.Confirm(question)
	if err != nil {
		return err
	}
	if !yes {
		return prompt.ErrCanceled
	}
	return nil
}
