package syncer

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
)

// sharedFolder is another folder that a target also reads.
type sharedFolder struct {
	dir     string // in the user's home
	env     string // names another place for the folder
	setting string // turns it off for skills
	agents  bool   // the target loads agents from there too
	wins    bool   // an item there can replace the one that hs writes
}

type sharedReader struct {
	target, name string
	nested       bool   // an agent may also be NAME/agent.md
	advice       string // how to stop it from loading an original skill
	folders      []sharedFolder
}

func (r sharedReader) files(agent string) []string {
	files := []string{agent + ".md"}
	if r.nested {
		files = append(files, filepath.Join(agent, "agent.md"))
	}
	return files
}

// hs never reads the contents of these folders.
var sharedReaders = []sharedReader{
	{"antigravity", "Antigravity", true, "", []sharedFolder{
		{dir: ".agents"}, {dir: ".gemini", agents: true, wins: true}, {dir: filepath.Join(".gemini", "antigravity-cli"), agents: true, wins: true},
	}},
	{"muse", "Muse Code", false, "a Muse Code setting can stop this; see its documentation", []sharedFolder{{dir: ".agents"}, {dir: ".claude"}, {dir: ".codex", env: "CODEX_HOME"}}},
	{"grok", "Grok", false, "", []sharedFolder{
		{dir: ".agents"}, {dir: ".claude", setting: "GROK_CLAUDE_SKILLS_ENABLED", agents: true},
		{dir: ".cursor", setting: "GROK_CURSOR_SKILLS_ENABLED"}, {dir: ".grok", agents: true},
	}},
}

// warnShared runs after every target is planned, so it also sees the files
// that this run is about to create or remove.
func (b *batch) warnShared() error {
	if b.ImportInto != "" {
		return nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	planned := map[string]bool{}
	for _, op := range b.report.Operations {
		planned[key(op.Destination)] = op.Action != "remove"
	}
	exists := func(path string) bool {
		if after, changing := planned[key(path)]; changing {
			return after
		}
		_, err := os.Lstat(path)
		return err == nil
	}
	for _, reader := range sharedReaders {
		i := slices.IndexFunc(b.Input.Targets, func(t inspection.Target) bool { return t.Name == reader.target })
		if i < 0 {
			continue
		}
		for _, folder := range reader.folders {
			dir := filepath.Join(home, folder.dir)
			if value := os.Getenv(folder.env); folder.env != "" && filepath.IsAbs(value) {
				dir = filepath.Clean(value)
			}
			if key(dir) != key(b.Input.Targets[i].Root) {
				b.warnSharedFolder(reader, folder, dir, exists)
			}
		}
	}
	return nil
}

func (b *batch) warnSharedFolder(reader sharedReader, folder sharedFolder, dir string, exists func(string) bool) {
	warn := func(format string, args ...any) {
		b.report.Warnings = append(b.report.Warnings, fmt.Sprintf(format, args...))
	}
	for _, rename := range b.report.SkillRenames {
		path := filepath.Join(dir, "skills", rename.SourceName)
		if rename.Target != reader.target || rename.Reason != agentname.NativeSkill || !exists(path) {
			continue
		}
		advice := reader.advice
		if advice == "" {
			advice = "hs knows no setting that stops this"
		}
		if folder.setting != "" {
			advice = "set " + folder.setting + "=false to stop this"
		}
		warn("%s: %s also loads your original `%s` from %s; %s", reader.target, reader.name, rename.SourceName, path, advice)
	}
	// Some files that hs still owns there have their own warning.
	replaces := func(kind, name string) {
		path := filepath.Join(dir, kind, name)
		if folder.wins && !b.leftovers[key(path)] && exists(path) {
			warn("%s: %s can use %s instead of the one hs writes", reader.target, reader.name, path)
		}
	}
	for _, name := range b.Input.Portability.Shared {
		if next := b.Input.SkillNames[reader.target].Names[name]; next != "" {
			name = next
		}
		replaces("skills", name)
	}
	for _, render := range b.Input.Rendered {
		if render.Target != reader.target || !folder.agents {
			continue
		}
		for _, agent := range render.Agents {
			for _, file := range reader.files(agent.Name) {
				replaces("agents", file)
			}
		}
		for _, name := range render.Skipped { // source agents that are not synced there
			for _, file := range reader.files(name) {
				if path := filepath.Join(dir, "agents", file); exists(path) {
					warn("%s can still load %s from %s.", reader.name, name, path)
				}
			}
		}
	}
}
