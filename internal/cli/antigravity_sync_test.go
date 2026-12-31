package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestSyncAntigravityRenamesAndSettles(t *testing.T) {
	base := syntheticHome(t)
	for _, name := range []string{"research", "self", "lead"} {
		claudeAgent(t, base, name, "Ask @research")
	}
	claudeSkill(t, base, "memory", "Text")
	claudeSkill(t, base, "notes", "Use /memory")
	setSource(t, "claude-code")
	mockLauncher(t, base, "agy")
	got := runSync(t, 0)
	root := filepath.Join(base, ".gemini", "config")
	if got.Status != "synced" || !slices.Equal(got.Targets, []string{"antigravity"}) || len(got.AgentRenames) != 2 || len(got.SkillRenames) != 1 {
		t.Fatalf("%+v", got)
	}
	for _, path := range []string{"agents/research-custom.md", "agents/self-custom.md", "agents/lead.md", "skills/memory-custom/SKILL.md", "skills/notes/SKILL.md"} {
		readFile(t, filepath.Join(root, path))
	}
	if text := readFile(t, filepath.Join(root, "agents", "lead.md")); !strings.Contains(text, "tools: [read_file, run_command, manage_task, edit_file, write_file, search_web, invoke_subagent]\ninheritMcp: true\n") {
		t.Fatal(text)
	}
	if again := runSync(t, 0); again.Status != "clean" || !mentions(again.Warnings, "skill `notes` still mentions skill `memory`") {
		t.Fatalf("%+v", again)
	}
	if text := plainText(t, "--dry-run"); strings.Contains(text, "Cursor") || strings.Contains(text, "Gemini") {
		t.Fatal(text)
	}
}

func TestSyncAntigravityIsSelectedOnlyByItsLauncher(t *testing.T) {
	base := syntheticHome(t)
	writeFile(t, filepath.Join(base, ".gemini", "settings.json"), "{}")
	found := func() detection {
		for _, item := range discover(nil, func(string) []string { return nil }).Harnesses {
			if item.Name == "antigravity" {
				return item
			}
			if item.Name == "gemini" {
				t.Fatal("gemini is still detected")
			}
		}
		t.Fatal("antigravity is not detected at all")
		return detection{}
	}
	mockLauncher(t, base, "gemini")
	if item := found(); item.AutoTarget || item.State != "not_found_in_checked_locations" {
		t.Fatalf("%+v", item)
	}
	writeFile(t, filepath.Join(base, ".gemini", "config", "mcp.json"), "{}")
	if item := found(); item.AutoTarget || item.Root != filepath.Join(base, ".gemini", "config") {
		t.Fatalf("%+v", item)
	}
	mockLauncher(t, base, "agy")
	if item := found(); !item.AutoTarget {
		t.Fatalf("%+v", item)
	}
}

// Everything in ~/.gemini that hs does not own has to survive a cleanup next
// to a sync that writes inside the same folder.
func TestSyncPruneRetiredGeminiLeavesTheRestOfItsFolder(t *testing.T) {
	gemini := retiredCase{name: "gemini", dir: ".gemini"}
	for _, args := range [][]string{nil, {"--copy-skills"}} {
		base, root := oldFiles(t, gemini, args...)
		kept := map[string]string{}
		for _, path := range []string{
			"settings.json", "oauth_creds.json", "history/chat.json", "GEMINI.md", "tmp/x", "antigravity-cli/skills/own/SKILL.md", "antigravity-cli/agents/own.md",
			"config/mcp_config.json", "config/skills/own/SKILL.md", "config/agents/own.md", "skills/own/SKILL.md", "agents/own.md",
		} {
			path = filepath.Join(root, filepath.FromSlash(path))
			kept[path] = "mine: " + path
			writeFile(t, path, kept[path])
		}
		mockLauncher(t, base, "agy")
		first := runSync(t, 0)
		if first.Status != "synced" || !mentions(first.Warnings, "Gemini CLI is no longer supported, but hs still owns 2 items in "+filepath.Join(root, "agents"), "Antigravity reads that folder too, and files there can take priority over the new ones.") {
			t.Fatalf("%+v", first)
		}
		config := filepath.Join(root, "config")
		written := tree(t, config)
		if got := runSync(t, 0, "--prune"); got.Status != "synced" || len(got.Completed) != 4 || ownedUnder(t, filepath.Join(root, "skills"))+ownedUnder(t, filepath.Join(root, "agents")) != 0 {
			t.Fatalf("%+v", got)
		}
		if !reflect.DeepEqual(written, tree(t, config)) || ownedUnder(t, config) != 4 {
			t.Fatal("the new folder changed", tree(t, config))
		}
		for path, text := range kept {
			if readFile(t, path) != text {
				t.Fatal("changed", path)
			}
		}
		if left := cursorFiles(t, root); !slices.Equal(left, []string{"skills/own", "agents/own.md"}) {
			t.Fatal(left)
		}
		if got := runSync(t, 0, "--prune"); got.Status != "clean" || mentions(got.Warnings, "Gemini CLI") {
			t.Fatalf("%+v", got)
		}
		runText(t, 0, "rollback", "--yes")
		if len(cursorFiles(t, root)) != 6 || !reflect.DeepEqual(written, tree(t, config)) {
			t.Fatal(cursorFiles(t, root))
		}
	}
}

// Gemini CLI may have used both folders, so each is checked by itself.
func TestSyncPruneRetiredGeminiChecksBothHomes(t *testing.T) {
	gemini := retiredCase{name: "gemini", dir: ".gemini"}
	setup := func(t *testing.T) (base, home, other string) {
		base, home = oldFiles(t, gemini)
		other = filepath.Join(base, "elsewhere", ".gemini")
		runSync(t, 0, "--target-root-for", "grok="+other)
		markOwner(t, other, "grok", "gemini")
		mockLauncher(t, base, "agy")
		t.Setenv("GEMINI_CLI_HOME", filepath.Join(base, "elsewhere"))
		return base, home, other
	}
	t.Run("both", func(t *testing.T) {
		_, home, other := setup(t)
		first := runSync(t, 0)
		for _, root := range []string{home, other} {
			// Antigravity reads only the folder in the user's home.
			if !mentions(first.Warnings, "hs still owns 2 items in "+filepath.Join(root, "agents"), "hs --prune") || mentions(first.Warnings, filepath.Join(root, "agents"), "take priority") != (root == home) {
				t.Fatal(root, first.Warnings)
			}
		}
		if got := runSync(t, 0, "--prune"); len(got.Completed) != 8 || len(cursorFiles(t, home))+len(cursorFiles(t, other)) != 0 {
			t.Fatalf("%+v", got)
		}
		runText(t, 0, "rollback", "--yes")
		if len(cursorFiles(t, home)) != 4 || len(cursorFiles(t, other)) != 4 {
			t.Fatal(cursorFiles(t, home), cursorFiles(t, other))
		}
		// Without the variable, only the usual folder is known.
		for _, value := range []string{"", "relative"} {
			t.Setenv("GEMINI_CLI_HOME", value)
			if got := runSync(t, 0); mentions(got.Warnings, other) || !mentions(got.Warnings, filepath.Join(home, "agents")) {
				t.Fatal(value, got.Warnings)
			}
		}
	})
	t.Run("one in use", func(t *testing.T) {
		_, home, other := setup(t)
		// Grok cannot claim an existing Gemini profile. A conflicting request
		// must also leave the other home intact.
		if got := runSync(t, 3, "--prune", "--target-root-for", "grok="+home); got.Status != "conflict" || len(cursorFiles(t, home)) != 4 || len(cursorFiles(t, other)) != 4 {
			t.Fatalf("%+v", got)
		}
		// Non-conflicting targets nested inside both folders still protect
		// the four old files without blocking cleanup in the other home.
		before := tree(t, home)
		got := runSync(t, 0, "--prune", "--target-root-for", "grok="+filepath.Join(home, "agents", "nested"), "--target-root-for", "omp="+filepath.Join(home, "skills", "nested"))
		after := tree(t, home, filepath.Join(home, "agents", "nested"), filepath.Join(home, "skills", "nested"))
		if !reflect.DeepEqual(before, after) || len(cursorFiles(t, other)) != 0 {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("one written for another harness", func(t *testing.T) {
		_, home, other := setup(t)
		markOwner(t, other, "gemini", "grok")
		if got := runSync(t, 0, "--prune"); len(cursorFiles(t, home)) != 0 || len(cursorFiles(t, other)) != 4 || !mentions(got.Warnings, "kept "+filepath.Join(other, "skills"), "written for grok") {
			t.Fatalf("%+v", got)
		}
	})
	t.Run("one is the user's home by another route", func(t *testing.T) {
		base, home, _ := setup(t)
		t.Setenv("GEMINI_CLI_HOME", base+string(filepath.Separator))
		if got := runSync(t, 0, "--prune"); got.Status != "synced" || len(cursorFiles(t, home)) != 0 {
			t.Fatalf("%+v", got)
		}
	})
}

func TestSyncAntigravityReportsFilesThatReplaceItsOwn(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "lead", "Text")
	claudeAgent(t, base, "other", "Text")
	claudeSkill(t, base, "notes", "Text")
	claudeSkill(t, base, "memory", "Text")
	mine := []string{filepath.Join(base, ".gemini", "agents", "lead.md"), filepath.Join(base, ".gemini", "skills", "notes"), filepath.Join(base, ".gemini", "antigravity-cli", "skills", "notes")}
	writeFile(t, mine[0], "mine")
	writeFile(t, filepath.Join(mine[1], "SKILL.md"), "mine")
	writeFile(t, filepath.Join(mine[2], "SKILL.md"), "mine")
	mine = append(mine, filepath.Join(base, ".gemini", "agents", "other", "agent.md"))
	writeFile(t, mine[3], "mine")
	original := filepath.Join(base, ".agents", "skills", "memory")
	writeFile(t, filepath.Join(original, "SKILL.md"), "mine")
	got := runSync(t, 0, "--source", "claude-code", "--target", "antigravity")
	for _, path := range mine {
		if !mentions(got.Warnings, "antigravity: Antigravity can use "+path+" instead of the one hs writes") {
			t.Fatal(path, got.Warnings)
		}
	}
	if !mentions(got.Warnings, "Antigravity also loads your original `memory` from "+original, "no setting") || mentions(got.Warnings, "other.md") || mentions(got.Warnings, "lead", "agent.md") {
		t.Fatal(got.Warnings)
	}
}

func TestSyncImportsOldGeminiFilesThroughAntigravity(t *testing.T) {
	for _, into := range []string{"omp", "claude-code"} {
		base, root := oldFiles(t, retiredCase{name: "gemini", dir: ".gemini"})
		for name, field := range map[string]string{"open": "tools: ['*']", "plain": "kind: local", "partial": "tools: [read_file, replace]", "odd": "tools: [replace]"} {
			writeFile(t, filepath.Join(root, "agents", name+".md"), "---\nname: "+name+"\ndescription: Mine\n"+field+"\n---\nText\n")
		}
		writeFile(t, filepath.Join(root, "skills", "own", "SKILL.md"), "---\nname: own\ndescription: Mine\n---\nText\n")
		if err := os.MkdirAll(filepath.Join(base, ".omp", "agent"), 0700); err != nil {
			t.Fatal(err)
		}
		setSource(t, into)
		got := runSync(t, 0, "--import-from", "antigravity", "--source-root", root)
		if len(got.Completed) != 5 || !mentions(got.Warnings, "Skipped 4 managed or linked definitions") {
			t.Fatalf("%+v", got)
		}
		if into == "claude-code" {
			if !mentions(got.Warnings, `source field "tools" is not translated`) {
				t.Fatal(got.Warnings)
			}
			continue
		}
		for name, want := range map[string]string{"open": "description: \"Mine\"\n---\n", "plain": "tools: [read, grep, glob]\nmcp: none\n", "partial": "tools: [read]\nmcp: none\n", "odd": "tools: []\nmcp: none\n"} {
			if text := readFile(t, ompAgentPath(base, name)); !strings.Contains(text, want) {
				t.Errorf("%s: %s", name, text)
			}
		}
	}
}

func TestSyncAntigravityRemovesDelegationWhenMCPIsDenied(t *testing.T) {
	base := syntheticHome(t)
	source := claudeAgent(t, base, "lead", "Review")
	dest := filepath.Join(base, ".gemini", "config", "agents", "lead.md")
	args := []string{"--source", "claude-code", "--target", "antigravity"}
	runSync(t, 0, args...)
	before := readFile(t, dest)
	if !strings.Contains(before, "invoke_subagent") {
		t.Fatal(before)
	}
	writeFile(t, source, "---\nname: lead\ndescription: Review\ntools: Read, Agent\n---\nReview\n")
	preview := runSync(t, 0, with(args, "--dry-run")...)
	if !mentions(preview.Warnings, "agent `lead`", "delegation disabled") || readFile(t, dest) != before {
		t.Fatal(preview.Warnings)
	}
	runSync(t, 0, args...)
	if got := readFile(t, dest); !strings.Contains(got, "tools: [read_file, send_message]\nexcludeDefaultComponents: true\ninheritMcp: false\n") || strings.Contains(got, "invoke_subagent") {
		t.Fatal(got)
	}
	if got := runSync(t, 0, args...); got.Status != "clean" {
		t.Fatal(got.Status)
	}
}

func TestSyncGroupsAntigravityLimitNotes(t *testing.T) {
	base := syntheticHome(t)
	writeFile(t, filepath.Join(base, ".claude", "agents", "a.md"), "---\nname: a\ndescription: Text\ntools: Read, Grep\n---\nText\n")
	writeFile(t, filepath.Join(base, ".claude", "agents", "b.md"), "---\nname: b\ndescription: Text\ndisallowedTools: Edit\n---\nText\n")
	text := plainText(t, "--source", "claude-code", "--target", "antigravity", "--dry-run")
	if !strings.Contains(text, "antigravity: Antigravity may not enforce the MCP limits of `a`. See --verbose.") || !strings.Contains(text, "antigravity: access reduced for `a`. See --verbose.") {
		t.Fatal(text)
	}
}

// A file that hs owns there without any other warning still has to be named.
func TestSyncAntigravityReportsOwnedFilesThatReplaceItsOwn(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "lead", "Text")
	setSource(t, "claude-code")
	runSync(t, 0, "--target-root-for", "grok="+filepath.Join(base, ".gemini"))
	path := filepath.Join(base, ".gemini", "agents", "lead.md")
	if got := runSync(t, 0, "--target", "antigravity"); !mentions(got.Warnings, "Antigravity can use "+path+" instead") || mentions(got.Warnings, "Gemini CLI") {
		t.Fatal(got.Warnings)
	}
}
