package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/state"
)

func TestSyncGrokRenamesAndSettles(t *testing.T) {
	base := syntheticHome(t)
	claudeSkill(t, base, "code-review", "Text")
	claudeSkill(t, base, "notes", "Run /code-review.")
	claudeAgent(t, base, "explore", "Text")
	writeFile(t, filepath.Join(base, ".claude", "agents", "lead.md"), "---\nname: lead\ndescription: Lead\ntools: Read, Task(explore)\n---\nAsk @explore.\n")
	args := []string{"--source", "claude-code", "--target", "grok"}
	got := runSync(t, 0, args...)
	if len(got.AgentRenames) != 1 || got.AgentRenames[0].Name != "explore-custom" || got.AgentRenames[0].Reason != "native_agent" || len(got.SkillRenames) != 1 || got.SkillRenames[0].Name != "code-review-custom" || got.SkillRenames[0].Reason != "native_skill" {
		t.Fatalf("%+v", got)
	}
	root := filepath.Join(base, ".grok")
	lead := readFile(t, filepath.Join(root, "agents", "lead.md"))
	if !strings.Contains(lead, "tools: [read_file, \"Agent(explore-custom)\"]\n") || !strings.Contains(lead, "\ncapabilityMode: read-only\n") || !strings.Contains(lead, "target=grok ") {
		t.Fatal(lead)
	}
	if text := readFile(t, filepath.Join(root, "agents", "explore-custom.md")); strings.Contains(text, "tools:") || strings.Contains(text, "capabilityMode") {
		t.Fatal(text)
	}
	if text := readFile(t, filepath.Join(root, "skills", "code-review-custom", "SKILL.md")); !strings.Contains(text, "name: 'code-review-custom'") {
		t.Fatal(text)
	}
	for _, name := range []string{"agents/explore.md", "skills/code-review"} {
		if _, err := os.Lstat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
	if !mentions(got.Warnings, "agent `lead`: Grok may not enforce this agent's tool limits in one of its run modes.") {
		t.Fatal(got.Warnings)
	}
	if text := plainText(t, with(args, "--dry-run")...); strings.Count(text, "may not enforce the tool limits of `lead`. See --verbose.") != 1 {
		t.Fatal(text)
	}
	if again := runSync(t, 0, args...); again.Status != "clean" || len(again.SkillRenames)+len(again.AgentRenames) != 2 {
		t.Fatalf("%+v", again)
	}
}

// A renamed skill does not stop Grok from also reading the original.
func TestSyncGrokReportsSharedSkills(t *testing.T) {
	base := syntheticHome(t)
	claudeSkill(t, base, "pdf", "Text")
	claudeSkill(t, base, "notes", "Text")
	writeFile(t, filepath.Join(base, ".cursor", "skills", "pdf", "SKILL.md"), "mine")
	writeFile(t, filepath.Join(base, ".grok", "skills", "pdf", "SKILL.md"), "mine")
	args := []string{"--source", "claude-code", "--target", "grok", "--target", "codex"}
	shared := func(dir string) string { return "original `pdf` from " + filepath.Join(base, dir, "skills", "pdf") }
	// The first run creates the Codex copy that Grok then also reads.
	for _, more := range [][]string{{"--dry-run"}, {}, {}} {
		got := runSync(t, 0, with(args, more...)...)
		if !mentions(got.Warnings, shared(".claude"), "GROK_CLAUDE_SKILLS_ENABLED=false") || !mentions(got.Warnings, shared(".cursor"), "GROK_CURSOR_SKILLS_ENABLED=false") || !mentions(got.Warnings, shared(".agents"), "no setting") {
			t.Fatalf("%v: %v", more, got.Warnings)
		}
		if mentions(got.Warnings, shared(".grok")) || mentions(got.Warnings, "original `notes`") {
			t.Fatal(got.Warnings)
		}
	}
	t.Setenv("GROK_HOME", filepath.Join(base, "grok-home"))
	if got := runSync(t, 0, args...); !mentions(got.Warnings, shared(".grok")) {
		t.Fatal(got.Warnings)
	}
	readFile(t, filepath.Join(base, "grok-home", "skills", "pdf-custom", "SKILL.md"))
}

func TestSyncGrokIsSelectedOnlyByItsLauncher(t *testing.T) {
	base := syntheticHome(t)
	writeFile(t, filepath.Join(base, ".grok", "config.toml"), "")
	grok := func() detection {
		for _, item := range discover(nil, func(string) []string { return nil }).Harnesses {
			if item.Name == "grok" {
				return item
			}
		}
		t.Fatal("grok is not detected at all")
		return detection{}
	}
	mockLauncher(t, base, "agent")
	mockLauncher(t, base, "cursor-agent")
	if item := grok(); item.AutoTarget || item.Root != filepath.Join(base, ".grok") {
		t.Fatalf("%+v", item)
	}
	mockLauncher(t, base, "grok")
	if item := grok(); !item.AutoTarget || strings.Contains(strings.Join(item.CheckedScope, " "), "agent") {
		t.Fatalf("%+v", item)
	}
	if got := runSync(t, 0, "--source", "opencode"); !slices.Equal(got.Targets, []string{"grok"}) {
		t.Fatalf("%+v", got)
	}
	t.Setenv("GROK_HOME", "relative")
	if item := grok(); item.AutoTarget || item.State != "unknown" {
		t.Fatalf("%+v", item)
	}
	if got := runSync(t, 3, "--source", "opencode", "--target", "grok"); !strings.Contains(got.Errors[0], "GROK_HOME") {
		t.Fatalf("%+v", got)
	}
	if got := runSync(t, 3, "--source", "grok", "--target", "codex"); !strings.Contains(got.Errors[0], "GROK_HOME must be absolute") {
		t.Fatalf("%+v", got)
	}
}

func TestSyncImportsOldCursorFilesThroughGrok(t *testing.T) {
	for _, into := range []string{"omp", "claude-code"} {
		t.Run(into, func(t *testing.T) {
			base, cursor := oldCursor(t)
			for name, field := range map[string]string{"reader": "readonly: true", "writer": "readonly: false", "odd": "readonly: maybe", "servers": "mcpServers: {x: {}}"} {
				writeFile(t, filepath.Join(cursor, "agents", name+".md"), "---\nname: "+name+"\ndescription: Mine\n"+field+"\n---\nText\n")
			}
			writeFile(t, filepath.Join(cursor, "skills", "own", "SKILL.md"), "---\nname: own\ndescription: Mine\n---\nText\n")
			if err := os.MkdirAll(filepath.Join(base, ".omp", "agent"), 0700); err != nil {
				t.Fatal(err)
			}
			setSource(t, into)
			got := runSync(t, 0, "--import-from", "grok", "--source-root", cursor)
			if len(got.Completed) != 5 || !mentions(got.Warnings, "Skipped 4 managed or linked definitions") {
				t.Fatalf("%+v", got)
			}
			if into == "claude-code" {
				// Older harnesses get no limits, so the lost field is named.
				if text := readFile(t, filepath.Join(base, ".claude", "agents", "reader.md")); strings.Contains(text, "readonly") || !mentions(got.Warnings, `source field "readonly" is not translated`) || !mentions(got.Warnings, `source field "mcpServers" is not translated`) {
					t.Fatal(text, got.Warnings)
				}
				return
			}
			for name, want := range map[string]string{"reader": "tools: [read, grep, glob]\nmcp: none\n", "writer": "description: \"Mine\"\n---\n", "odd": "tools: []\nmcp: none\n", "servers": "tools: []\nmcp: none\n"} {
				if text := readFile(t, ompAgentPath(base, name)); !strings.Contains(text, want) {
					t.Errorf("%s: %s", name, text)
				}
			}
			m, err := state.ParseManifest([]byte(readFile(t, syncStatePath(t))))
			if err != nil || len(m.Imports) != 5 || m.Imports[0].From != "grok" {
				t.Fatalf("%+v %v", m.Imports, err)
			}
		})
	}
}
