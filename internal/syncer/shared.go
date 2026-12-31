package syncer

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
)

// sharedFolder is another folder that a target also reads.
type sharedFolder struct {
	dir     string // in the user's home
	env     string // names another place for the folder
	setting string // turns it off for skills
	agents  string // harness whose agents the target also loads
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
	{"droid", "Factory Droid", false, "", []sharedFolder{{dir: ".agent"}, {dir: ".agents"}}},
	{"kiro", "Kiro CLI", false, "", []sharedFolder{{dir: ".agents"}}},
	{"antigravity", "Antigravity", true, "", []sharedFolder{
		{dir: ".agents"}, {dir: ".gemini", agents: "gemini", wins: true}, {dir: filepath.Join(".gemini", "antigravity-cli"), agents: "antigravity", wins: true},
	}},
	{"muse", "Muse Code", false, "a Muse Code setting can stop this; see its documentation", []sharedFolder{{dir: ".agents"}, {dir: ".claude"}, {dir: ".codex", env: "CODEX_HOME"}}},
	{"grok", "Grok", false, "", []sharedFolder{
		{dir: ".agents"}, {dir: ".claude", setting: "GROK_CLAUDE_SKILLS_ENABLED", agents: "claude-code"},
		{dir: ".cursor", setting: "GROK_CURSOR_SKILLS_ENABLED"}, {dir: ".grok", agents: "grok"},
	}},
}

// warnShared runs after every target is planned, so it also sees the files
// that this run is about to create or remove.
func (b *batch) warnShared() error {
	if b.ImportInto != "" && b.ImportInto != "grok" && !b.Input.Offline(b.ImportInto) {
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
		target := b.Input.Targets[i]
		agentDirs := map[string]string{}
		for _, folder := range reader.folders {
			dir := filepath.Join(home, folder.dir)
			if value := os.Getenv(folder.env); folder.env != "" && filepath.IsAbs(value) {
				dir = filepath.Clean(value)
			}
			if key(dir) == key(target.Root) {
				continue
			}
			if b.Input.Offline(target.Name) {
				warnSkill := func(name string) {
					if path := filepath.Join(dir, "skills", name); exists(path) {
						b.report.Warnings = append(b.report.Warnings, reader.name+" may independently discover "+path)
					}
				}
				for _, name := range b.Input.Portability.Shared {
					warnSkill(name)
				}
				for _, excluded := range b.Input.Portability.Excluded {
					warnSkill(excluded.Name)
				}
			}
			if b.ImportInto == "" || b.Input.Offline(target.Name) {
				b.warnSharedFolder(reader, folder, dir, exists)
			}
			if folder.agents != "" {
				agentDirs[filepath.Join(dir, "agents")] = folder.agents
			}
		}
		for _, render := range b.Input.Rendered {
			if render.Target != reader.target {
				continue
			}
			for _, skipped := range render.Skipped {
				warn := func(name, path string) {
					if exists(path) {
						b.report.Warnings = append(b.report.Warnings, fmt.Sprintf("%s can still load %s from %s.", reader.name, name, path))
					}
				}
				names, original := b.skippedNames(skipped, target)
				if reader.target == "grok" && original != "" {
					warn(original, filepath.Join(target.Root, "agents", original+".md"))
				}
				for dir, harness := range agentDirs {
					if reader.target == "grok" {
						b.sharedAliases(harness, dir, skipped, names, warn)
					}
					for _, name := range names {
						for _, file := range reader.files(name) {
							warn(name, filepath.Join(dir, file))
						}
					}
				}
			}
		}
	}
	return nil
}

// Grok can load an agent under another harness's collision name, or under
// its own earlier name in ~/.grok after GROK_HOME changes.
func (b *batch) sharedAliases(harness, dir, skipped string, names []string, warn func(string, string)) {
	for _, rename := range b.report.AgentRenames {
		if key(filepath.Dir(rename.Destination)) == key(dir) && slices.Contains(names, rename.SourceName) {
			warn(rename.Name, rename.Destination)
		}
	}
	renderer := inspection.Renderer(harness)
	for path, entry := range b.owned {
		if entry.Kind != "file" || b.sources[path] != "" || key(filepath.Dir(path)) != key(dir) {
			continue
		}
		file, ok := strings.CutSuffix(filepath.Base(path), ".md")
		if !ok {
			continue
		}
		if source, ok := b.Input.Names.Source(renderer, agentname.Agent, file); ok && slices.Contains(names, source) {
			warn(file, path)
		}
	}
	for _, path := range b.olderImports(harness, dir, ".md", skipped) {
		name := strings.TrimSuffix(filepath.Base(path), ".md")
		if !slices.Contains(names, name) {
			warn(name, path)
		}
	}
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
		action, advice := "also loads", "hs knows no setting that stops this"
		if folder.setting != "" {
			advice = "set " + folder.setting + "=false to stop this"
		} else if reader.advice != "" {
			action, advice = "may also load", reader.advice
		}
		warn("%s: %s %s your original `%s` from %s; %s", reader.target, reader.name, action, rename.SourceName, path, advice)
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
		if render.Target != reader.target || folder.agents == "" {
			continue
		}
		for _, agent := range render.Agents {
			for _, file := range reader.files(agent.Name) {
				replaces("agents", file)
			}
		}
	}
}
