package cli

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"harness-sync/internal/agentname"
	"harness-sync/internal/inspection"
	"harness-sync/internal/syncer"
)

func TestSyncMuseDigitImportRestoresOnlyRecordedNames(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "python3-expert", "Imported")
	dir := filepath.Join(base, ".config", "muse", "agents")
	writeFile(t, filepath.Join(dir, "three-d.md"), "---\nname: three-d\ndescription: Local\n---\nBody\n")
	setSource(t, "muse")
	got := runSync(t, 0, "--import-from", "claude-code")
	want := syncer.Rename{Target: "muse", SourceName: "python3-expert", Name: "python-three-expert", Reason: agentname.UnsupportedName, Destination: filepath.Join(dir, "python-three-expert.md")}
	if !slices.Equal(got.AgentRenames, []syncer.Rename{want}) {
		t.Fatalf("import: %+v", got.AgentRenames)
	}
	if again := runSync(t, 0, "--import-from", "claude-code"); len(again.Completed) != 0 {
		t.Fatalf("repeat import wrote: %+v", again.Completed)
	}
	got = runSync(t, 0, "--target", "claude-code", "--target", "codex")
	codex := filepath.Join(base, ".codex", "agents")
	want = syncer.Rename{Target: "codex", SourceName: "python-three-expert", Name: "python3-expert", Reason: agentname.OriginalName, Destination: filepath.Join(codex, "python3-expert.toml")}
	if !slices.Equal(got.AgentRenames, []syncer.Rename{want}) {
		t.Fatalf("sync: %+v", got.AgentRenames)
	}
	readFile(t, want.Destination)
	readFile(t, filepath.Join(codex, "three-d.toml"))
}

// Every supported harness keeps its own agents and skills.
func TestSyncKeepsEveryHarnessName(t *testing.T) {
	clashes := map[string][2]string{ // agent, skill
		"opencode": {"explore", "report"}, "claude-code": {"general-purpose", "run"}, "codex": {"worker", "imagegen"},
		"pi": {"oracle", "council-mode"}, "copilot": {"task", "pr-stack"}, "devin-local": {"", "devin-cli"},
		"grok": {"browser-use", "pdf"}, "antigravity": {"research", "memory"}, "muse": {"workflow-subagent", "git"}, "omp": {"sonic", ""},
		"droid": {"worker", ""}, "kiro": {"default", ""},
	}
	for _, name := range assistantNames {
		if _, ok := clashes[name]; !ok || agentname.Checked[inspection.Renderer(name)] == "" {
			t.Errorf("%s has no names to check", name)
		}
	}
	for _, source := range []string{"claude-code", "opencode"} {
		t.Run(source, func(t *testing.T) {
			base := syntheticHome(t)
			args := []string{"--source", source, "--prepare-pi-agents"}
			var want []syncer.Rename
			for target, names := range clashes {
				if target == source {
					continue
				}
				args = append(args, "--target", target)
				for i, name := range names {
					if name == "" {
						continue
					}
					path := filepath.Join(base, ".config", "opencode", []string{"agents", "skills"}[i], name)
					switch {
					case source == "claude-code" && i == 0:
						claudeAgent(t, base, name, "Body")
					case source == "claude-code":
						claudeSkill(t, base, name, "Body")
					case i == 0:
						writeFile(t, path+".md", "---\ndescription: x\nmode: subagent\n---\nBody\n")
					default:
						writeFile(t, filepath.Join(path, "SKILL.md"), "---\nname: "+name+"\ndescription: x\n---\nBody\n")
					}
					reason := []string{agentname.NativeAgent, agentname.NativeSkill}[i]
					if target == "kiro" {
						reason = agentname.ReservedName
					}
					want = append(want, syncer.Rename{Target: target, SourceName: name, Name: name + "-custom", Reason: reason})
				}
			}
			r := runSync(t, 0, args...)
			var got []syncer.Rename
			for _, rename := range append(r.AgentRenames, r.SkillRenames...) {
				if _, err := os.Lstat(rename.Destination); err != nil {
					t.Error(err)
				}
				rename.Destination = ""
				got = append(got, rename)
			}
			for _, rename := range want {
				if !slices.Contains(got, rename) {
					t.Errorf("missing %+v", rename)
				}
			}
		})
	}
}
