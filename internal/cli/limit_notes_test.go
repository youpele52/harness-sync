package cli

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// plainText joins wrapped lines.
func plainText(t *testing.T, args ...string) string {
	t.Helper()
	return strings.Join(strings.Fields(runText(t, 0, args...)), " ")
}

func TestSyncNamesAgentsWhoseLimitsMayNotHold(t *testing.T) {
	base := syntheticHome(t)
	add := func(name string) {
		writeFile(t, filepath.Join(base, ".claude", "agents", name+".md"), "---\nname: "+name+"\ndescription: Text\ndisallowedTools: Bash\n---\nText\n")
	}
	claudeAgent(t, base, "open", "No limits")
	args := []string{"--source", "claude-code", "--target", "grok", "--dry-run"}
	const start = "grok: one of Grok Build's run modes may not enforce the tool limits of "
	if text := plainText(t, args...); strings.Contains(text, "may not enforce") {
		t.Fatal(text)
	}
	for i, want := range []string{"`a1`", "`a1`, `a2`", "", "", "`a1`, `a2`, `a3`, `a4` and 1 more agent", "`a1`, `a2`, `a3`, `a4` and 2 more agents"} {
		add(fmt.Sprintf("a%d", i+1))
		if text := plainText(t, args...); want != "" && (!strings.Contains(text, start+want+". See --verbose.") || strings.Count(text, "may not enforce") != 1) {
			t.Fatalf("%s: %s", want, text)
		}
	}
	// JSON and --verbose still name each agent.
	got := runSync(t, 0, args...)
	verbose := plainText(t, with(args, "--verbose")...)
	for i := range 6 {
		want := fmt.Sprintf("grok: agent `a%d`: Grok may not enforce this agent's tool limits in one of its run modes.", i+1)
		if !mentions(got.Warnings, want) || !strings.Contains(verbose, want) {
			t.Fatal(want, got.Warnings)
		}
	}
}

func TestSyncImportTextNamesLostLimits(t *testing.T) {
	for _, test := range []struct{ into, name string }{{"claude-code", "Claude Code"}, {"opencode", "OpenCode"}} {
		base, cursor := oldCursor(t)
		writeFile(t, filepath.Join(base, ".config", "opencode", "opencode.json"), "{}")
		writeFile(t, filepath.Join(cursor, "agents", "reader.md"), "---\nname: reader\ndescription: Mine\nreadonly: true\nmodel: fast\n---\nText\n")
		writeFile(t, filepath.Join(cursor, "agents", "tools.md"), "---\nname: tools\ndescription: Mine\ntools: [read_file]\nreadonly: true\n---\nText\n")
		setSource(t, test.into)
		want := "Limits not carried over to " + test.name + ": `readonly`, `tools`. Check the imported agents before you use them."
		args := []string{"--import-from", "grok", "--source-root", cursor}
		for _, more := range [][]string{{"--dry-run"}, {}} {
			if text := plainText(t, with(args, more...)...); strings.Count(text, want) != 1 || strings.Contains(text, "`model`") {
				t.Fatal(text)
			}
		}
		if text := plainText(t, with(args, "--dry-run", "--verbose")...); !strings.Contains(text, `source field "readonly"`) || strings.Contains(text, "Limits not carried over") {
			t.Fatal(text)
		}
	}
	// An ordinary sync to the older harnesses says no more than before.
	base := syntheticHome(t)
	writeFile(t, filepath.Join(base, ".claude", "agents", "lead.md"), "---\nname: lead\ndescription: Text\ntools: Read\n---\nText\n")
	if text := plainText(t, "--source", "claude-code", "--target", "codex", "--dry-run"); strings.Contains(text, "not carried over") || !strings.Contains(text, "Agent permissions and behavior may differ. See --verbose.") {
		t.Fatal(text)
	}
}

// The example from the review: readonly has to win over a longer tool list.
func TestSyncOldCursorReadonlyWinsOverTools(t *testing.T) {
	base, cursor := oldCursor(t)
	writeFile(t, filepath.Join(cursor, "agents", "x.md"), "---\nname: x\ndescription: Mine\nreadonly: true\ntools: [read_file, Shell, search_replace, Agent]\n---\nText\n")
	runSync(t, 0, "--source", "grok", "--source-root", cursor, "--target", "omp", "--switch-source")
	if text := readFile(t, ompAgentPath(base, "x")); !strings.Contains(text, "tools: [read]\nmcp: none\n") {
		t.Fatal(text)
	}
}

// omp and Grok lose access instead, so "not carried over" would mislead.
func TestSyncImportTextForMappedDefaults(t *testing.T) {
	base, _ := oldCursor(t)
	for name, front := range map[string]string{"hooked": "hooks: {PreToolUse: [{matcher: Bash, hooks: [{type: command, command: x}]}]}", "servers": "mcpServers: [x]"} {
		writeFile(t, filepath.Join(base, "mine", "agents", name+".md"), "---\nname: "+name+"\ndescription: Mine\n"+front+"\n---\nText\n")
	}
	writeFile(t, filepath.Join(base, ".omp", "agent", "agents", "own.md"), "---\nname: own\ndescription: Mine\n---\nText\n")
	setSource(t, "omp")
	text := plainText(t, "--import-from", "claude-code", "--source-root", filepath.Join(base, "mine"), "--dry-run")
	if want := "Some limits may work differently in Oh My Pi (omp), and access may be reduced: `hooks`, `mcpServers`. Check the imported agents before you use them."; !strings.Contains(text, want) || strings.Contains(text, "not carried over") {
		t.Fatal(text)
	}
}

func TestSyncImportNamesLimitsFromOpenCodeConfig(t *testing.T) {
	for config, want := range map[string]string{
		`{"permission": {"bash": "deny"}}`:                            "`permission` at the top level of opencode.json",
		`{"tools": {"write": false}, "permission": {"edit": "ask"}}`:  "`permission` at the top level of opencode.json, `tools` at the top level of opencode.json",
		`{"permission": {"bash": {"git *": "allow", "*": "deny"}}}`:   "`permission` at the top level of opencode.json",
		`{"permission": {"bash": "allow"}, "tools": {"write": true}}`: "",
	} {
		base := syntheticHome(t)
		writeFile(t, filepath.Join(base, ".config", "opencode", "opencode.json"), config)
		writeFile(t, filepath.Join(base, ".config", "opencode", "agents", "lead.md"), "---\ndescription: Mine\nmode: subagent\n---\nText\n")
		claudeAgent(t, base, "own", "Text")
		setSource(t, "claude-code")
		args := []string{"--import-from", "opencode", "--dry-run"}
		text, got := plainText(t, args...), runSync(t, 0, args...)
		if want == "" {
			if strings.Contains(text, "not carried over") || mentions(got.Warnings, "top level") {
				t.Fatal(text, got.Warnings)
			}
			continue
		}
		if !strings.Contains(text, "Limits not carried over to Claude Code: "+want+". Check") || !mentions(got.Warnings, "claude-code: source field \"permission\" at the top level of opencode.json is not translated") {
			t.Fatal(text, got.Warnings)
		}
		// An ordinary sync reports as before.
		setSource(t, "opencode")
		if got := runSync(t, 0, "--target", "copilot", "--dry-run"); mentions(got.Warnings, "top level") {
			t.Fatal(got.Warnings)
		}
	}
}
