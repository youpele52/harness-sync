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
	writeFile(t, filepath.Join(base, ".claude", "agents", "lead.md"), "---\nname: lead\ndescription: Lead\ndisallowedTools: Bash\n---\nAsk @explore.\n")
	args := []string{"--source", "claude-code", "--target", "grok"}
	got := runSync(t, 0, args...)
	if len(got.AgentRenames) != 1 || got.AgentRenames[0].Name != "explore-custom" || got.AgentRenames[0].Reason != "native_agent" || len(got.SkillRenames) != 1 || got.SkillRenames[0].Name != "code-review-custom" || got.SkillRenames[0].Reason != "native_skill" {
		t.Fatalf("%+v", got)
	}
	root := filepath.Join(base, ".grok")
	lead := readFile(t, filepath.Join(root, "agents", "lead.md"))
	if !strings.Contains(lead, "\nname: lead\n") || !strings.Contains(lead, "disallowedTools: [run_terminal_cmd") || !strings.Contains(lead, "target=grok ") {
		t.Fatal(lead)
	}
	if text := readFile(t, filepath.Join(root, "agents", "explore-custom.md")); !strings.Contains(text, "\nname: explore-custom\n") || strings.Contains(text, "tools:") || strings.Contains(text, "capabilityMode") {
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

func TestSyncGrokSkipsMCPRestrictionsAndReportsOlderCopies(t *testing.T) {
	base := syntheticHome(t)
	source := claudeAgent(t, base, "explore", "Original")
	args := []string{"--source", "claude-code", "--target", "grok"}
	runSync(t, 0, args...)
	old := filepath.Join(base, ".grok", "agents", "explore-custom.md")
	before := readFile(t, old)
	writeFile(t, source, "---\nname: explore\ndescription: Restricted\ntools: Read\n---\nRestricted\n")
	claudeSkill(t, base, "notes", "Text")
	for _, extra := range [][]string{{"--dry-run"}, {}} {
		got := runSync(t, 0, with(args, extra...)...)
		if !mentions(got.Warnings, "can still call MCP servers") || !mentions(got.Warnings, "agent `explore` is not synced there", old) || !mentions(got.Warnings, "can still load explore from", source) || readFile(t, old) != before {
			t.Fatal(got.Warnings)
		}
	}
	readFile(t, filepath.Join(base, ".grok", "skills", "notes", "SKILL.md"))
	if got := runSync(t, 0, with(args, "--prune")...); mentions(got.Warnings, old) {
		t.Fatal(got.Warnings)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) || !strings.Contains(readFile(t, source), "Restricted") {
		t.Fatal("prune should remove only the old copy", err)
	}
}

func TestSyncGrokPruneReportsSkippedAgentKeptForManagedSource(t *testing.T) {
	base := syntheticHome(t)
	mockLauncher(t, base, "grok")
	runSync(t, 0, "--source", "opencode", "--target", "claude-code")
	source := claudeAgent(t, base, "explore", "Original")
	setSource(t, "claude-code")
	runSync(t, 0, "--switch-source")
	old := filepath.Join(base, ".grok", "agents", "explore-custom.md")
	before := readFile(t, old)
	writeFile(t, source, "---\nname: explore\ndescription: Restricted\ntools: Read\n---\nRestricted\n")
	got := runSync(t, 0, "--prune")
	if !slices.Contains(got.Kept, old) || !mentions(got.Warnings, "agent `explore` is not synced there", old, "--prune does not cover it") || readFile(t, old) != before {
		t.Fatalf("%+v", got)
	}
}

func TestSyncGrokReportsEditableImportOfSkippedAgent(t *testing.T) {
	base := syntheticHome(t)
	writeFile(t, filepath.Join(base, ".grok", "agents", "local.md"), "---\nname: local\ndescription: Local\n---\nLocal\n")
	setSource(t, "grok")
	source := claudeAgent(t, base, "explore", "Original")
	args := []string{"--import-from", "claude-code"}
	runSync(t, 0, args...)
	old := filepath.Join(base, ".grok", "agents", "explore-custom.md")
	edited := readFile(t, old) + "Local edits\n"
	writeFile(t, old, edited)
	writeFile(t, source, "---\nname: explore\ndescription: Restricted\ntools: Read\n---\nRestricted\n")
	const skipped = "agent `explore` is not imported there"
	if got := runSync(t, 3, args...); !mentions(got.Errors, "explore", "restrict MCP") || !mentions(got.Warnings, skipped, old) {
		t.Fatalf("%+v", got)
	}
	claudeSkill(t, base, "pdf", "Text")
	for _, extra := range [][]string{{"--dry-run"}, {}} {
		got := runSync(t, 0, with(args, extra...)...)
		if !mentions(got.Warnings, skipped, old, "editable import") || mentions(got.Warnings, old, "--prune") || mentions(got.Warnings, "also loads your original `pdf`") || readFile(t, old) != edited {
			t.Fatalf("%+v", got)
		}
	}
	other := filepath.Join(base, "other")
	writeFile(t, filepath.Join(other, "agents", "explore.md"), readFile(t, source))
	if got := runSync(t, 3, with(args, "--source-root", other)...); mentions(got.Warnings, old) {
		t.Fatal(got.Warnings)
	}
	setSource(t, "claude-code")
	got := runSync(t, 0, "--switch-source", "--target", "grok", "--copy-skills", "--prune")
	if !mentions(got.Warnings, "agent `explore` is not synced there", old) || mentions(got.Warnings, old, "--prune") || readFile(t, old) != edited {
		t.Fatalf("%+v", got)
	}
}

func TestSyncGrokReportsSharedClaudeNameOfSkippedMuseImport(t *testing.T) {
	base := syntheticHome(t)
	museAgent(t, base, "mine")
	setSource(t, "muse")
	source := filepath.Join(base, ".claude", "agents", "a2.md")
	writeFile(t, source, "---\nname: a2\ndescription: Restricted\ntools: Read\n---\nRestricted\n")
	runSync(t, 0, "--import-from", "claude-code")
	got := runSync(t, 0, "--target", "grok")
	if !mentions(got.Warnings, "agent `a-two` is not synced there") || !mentions(got.Warnings, "Grok can still load a2 from", source) {
		t.Fatal(got.Warnings)
	}
	other := filepath.Join(base, "other")
	writeFile(t, filepath.Join(other, "agents", "a-two.md"), readFile(t, filepath.Join(museRoot(base), "agents", "a-two.md")))
	got = runSync(t, 0, "--target", "grok", "--source-root", other, "--switch-source", "--dry-run")
	if !mentions(got.Warnings, "agent `a-two` is not synced there") || mentions(got.Warnings, source) {
		t.Fatal(got.Warnings)
	}
}

func TestSyncGrokReportsSkippedOriginalInActiveRoot(t *testing.T) {
	base := syntheticHome(t)
	museAgent(t, base, "mine")
	setSource(t, "muse")
	source := filepath.Join(base, ".grok", "agents", "a2.md")
	const original = "---\nname: a2\ndescription: Check\n---\nOriginal\n"
	writeFile(t, source, original)
	runSync(t, 0, "--import-from", "grok")
	edited := filepath.Join(museRoot(base), "agents", "a-two.md")
	writeFile(t, edited, strings.Replace(readFile(t, edited), "\n---\n", "\ntools: [read_file]\n---\n", 1))
	for _, extra := range [][]string{{"--dry-run"}, {"--prune"}} {
		got := runSync(t, 0, with([]string{"--target", "grok"}, extra...)...)
		if !mentions(got.Warnings, "agent `a-two` is not synced there") || !mentions(got.Warnings, "Grok can still load a2 from", source) ||
			mentions(got.Warnings, source, "--prune") || readFile(t, source) != original {
			t.Fatalf("%+v", got)
		}
	}
	other := filepath.Join(base, "other")
	writeFile(t, filepath.Join(other, "agents", "a-two.md"), readFile(t, edited))
	got := runSync(t, 0, "--target", "grok", "--source-root", other, "--switch-source", "--dry-run")
	if !mentions(got.Warnings, "agent `a-two` is not synced there") || mentions(got.Warnings, source) {
		t.Fatal(got.Warnings)
	}
}

func TestSyncGrokImportMCPAndLiteralNames(t *testing.T) {
	base := syntheticHome(t)
	writeFile(t, filepath.Join(base, ".grok", "agents", "local.md"), "---\nname: local\ndescription: Local\n---\nLocal\n")
	setSource(t, "grok")
	source := filepath.Join(base, ".claude", "agents", "blocked.md")
	writeFile(t, source, "---\nname: blocked\ndescription: Test\ntools: Read\n---\nText\n")
	args := []string{"--import-from", "claude-code"}
	if got := runSync(t, 3, args...); !mentions(got.Errors, "blocked", "restrict MCP") || !mentions(got.Warnings, "Grok can still load blocked from", source) {
		t.Fatalf("%+v", got)
	}
	for _, name := range []string{"on", "123", "true", "probe-agent"} {
		writeFile(t, filepath.Join(base, ".claude", "agents", name+".md"), "---\nname: \""+name+"\"\ndescription: Test\n---\nText\n")
	}
	got := runSync(t, 0, args...)
	if !mentions(got.Warnings, "agent `blocked` is not imported there") || !mentions(got.Warnings, "Grok can still load blocked from", source) || len(got.Completed) != 4 {
		t.Fatalf("%+v", got)
	}
	path := filepath.Join(base, ".grok", "agents", "on.md")
	writeFile(t, path, strings.ReplaceAll(readFile(t, path), "\n", "\r\n"))
	runSync(t, 0, "--target", "codex")
	for _, name := range []string{"on", "123", "true", "probe-agent"} {
		readFile(t, filepath.Join(base, ".codex", "agents", name+".toml"))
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
