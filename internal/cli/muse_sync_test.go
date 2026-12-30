package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"harness-sync/internal/syncer"
)

const museNote = "Muse Code agents are not synced yet."

func museRoot(base string) string { return filepath.Join(base, ".config", "muse") }

func museSkill(t *testing.T, base, name string) string {
	t.Helper()
	dir := filepath.Join(museRoot(base), "skills", name)
	writeFile(t, filepath.Join(dir, "SKILL.md"), "---\nname: "+name+"\ndescription: x\n---\nBody\n")
	return dir
}

func museAgent(t *testing.T, base, name string) {
	t.Helper()
	writeFile(t, filepath.Join(museRoot(base), "agents", name+".md"), "---\nname: "+name+"\ndescription: x\n---\nBody\n")
}

func count(warnings []string, want string) (n int) {
	for _, text := range warnings {
		if text == want {
			n++
		}
	}
	return n
}

func TestSyncMuseTakesSkillsAndNamesEveryAgent(t *testing.T) {
	base := syntheticHome(t)
	for i := range 12 {
		claudeAgent(t, base, fmt.Sprintf("agent-%02d", i), "Use /doctor")
	}
	claudeSkill(t, base, "doctor", "Text")
	claudeSkill(t, base, "notes", "Use /doctor")
	setSource(t, "claude-code")
	mockLauncher(t, base, "muse")
	text := plainText(t, "--dry-run")
	if !strings.Contains(text, museNote) || !strings.Contains(text, "muse: agents not synced there: `agent-00`, `agent-01`, `agent-02`, `agent-03` and 8 more agents. See --verbose.") || strings.Contains(text, "agent-04") {
		t.Fatal(text)
	}
	for i, args := range [][]string{nil, nil, {"--status"}, {"--prune"}} {
		got := runSync(t, 0, args...)
		if want := []string{"synced", "clean"}[min(i, 1)]; got.Status != want || got.Exit != 0 || !slices.Equal(got.Targets, []string{"muse"}) || len(got.Stale) != 0 {
			t.Fatalf("%v %+v", args, got)
		}
		if count(got.Warnings, museNote) != 1 || mentions(got.Warnings, "agent `agent-00` still mentions") {
			t.Fatal(got.Warnings)
		}
		for i := range 12 {
			if count(got.Warnings, fmt.Sprintf("muse: agent `agent-%02d` is not synced there", i)) != 1 {
				t.Fatal(i, got.Warnings)
			}
		}
		if len(got.SkillRenames) != 1 || got.SkillRenames[0].Name != "doctor-custom" || len(got.AgentRenames) != 0 {
			t.Fatalf("%+v", got)
		}
	}
	readFile(t, filepath.Join(museRoot(base), "skills", "doctor-custom", "SKILL.md"))
	if _, err := os.Lstat(filepath.Join(museRoot(base), "agents")); !os.IsNotExist(err) {
		t.Fatal("hs wrote to the agents folder", err)
	}
}

func TestSyncMuseIgnoresItsOwnAgentsFolderAsATarget(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "lead", "Text")
	claudeSkill(t, base, "notes", "Text")
	museAgent(t, base, "lead")
	real := filepath.Join(museRoot(base), "agents")
	if err := os.Rename(real, filepath.Join(base, "mine")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(base, "mine"), real); err != nil {
		t.Skip(err)
	}
	before := tree(t, filepath.Join(base, "mine"))
	if got := runSync(t, 0, "--source", "claude-code", "--target", "muse"); got.Status != "synced" || len(got.Completed) != 1 {
		t.Fatalf("%+v", got)
	}
	if after := tree(t, filepath.Join(base, "mine")); len(after) != 1 || after[filepath.Join(base, "mine", "lead.md")] != before[filepath.Join(base, "mine", "lead.md")] {
		t.Fatal(after)
	}
}

func TestSyncMuseNamesSharedOriginals(t *testing.T) {
	for _, codex := range []string{"", "elsewhere"} {
		base := syntheticHome(t)
		original := claudeSkill(t, base, "plan", "Text")
		dirs := []string{original, filepath.Join(base, ".agents", "skills", "plan"), filepath.Join(base, ".codex", "skills", "plan")}
		t.Setenv("CODEX_HOME", "")
		if codex != "" {
			dirs[2] = filepath.Join(base, codex, "skills", "plan")
			t.Setenv("CODEX_HOME", filepath.Join(base, codex))
		}
		for _, dir := range dirs[1:] {
			writeFile(t, filepath.Join(dir, "SKILL.md"), "mine")
		}
		got := runSync(t, 0, "--source", "claude-code", "--target", "muse", "--dry-run")
		for _, dir := range dirs {
			if !mentions(got.Warnings, "muse: Muse Code also loads your original `plan` from "+dir+"; a Muse Code setting can stop this") {
				t.Fatal(dir, got.Warnings)
			}
		}
	}
}

func TestSyncMuseRootAndDetection(t *testing.T) {
	base := syntheticHome(t)
	claudeSkill(t, base, "notes", "Text")
	setSource(t, "claude-code")
	found := func() detection {
		items := discover(nil, func(string) []string { return nil }).Harnesses
		return items[slices.IndexFunc(items, func(item detection) bool { return item.Name == "muse" })]
	}
	museSkill(t, base, "own")
	if item := found(); item.AutoTarget || item.Root != museRoot(base) {
		t.Fatalf("a folder alone selects it: %+v", item)
	}
	mockLauncher(t, base, "muse-bin-1.5.5")
	if item := found(); item.AutoTarget {
		t.Fatalf("%+v", item)
	}
	mockLauncher(t, base, "muse")
	if item := found(); !item.AutoTarget {
		t.Fatalf("%+v", item)
	}
	t.Setenv("XDG_CONFIG_HOME", "")
	if item := found(); item.Root != museRoot(base) {
		t.Fatalf("%+v", item)
	}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(base, ".config"))
	saved := []string{"--state-dir", filepath.Dir(syncStatePath(t))} // on Linux the default folder follows XDG_CONFIG_HOME
	custom := filepath.Join(base, "xdg")
	t.Setenv("XDG_CONFIG_HOME", custom)
	if got := runSync(t, 0, saved...); len(got.Completed) != 1 || filepath.Dir(got.Completed[0]) != filepath.Join(custom, "muse", "skills") {
		t.Fatalf("%+v", got)
	}
	t.Setenv("XDG_CONFIG_HOME", "relative")
	if got := runSync(t, 3, with(saved, "--target", "muse")...); len(got.Errors) != 1 || !strings.Contains(got.Errors[0], "XDG_CONFIG_HOME") {
		t.Fatalf("%+v", got)
	}
	if got := runSync(t, 3, with(saved, "--source", "muse", "--target", "grok")...); len(got.Errors) != 1 || !strings.Contains(got.Errors[0], "XDG_CONFIG_HOME must be absolute") {
		t.Fatalf("%+v", got)
	}
}

// Muse Code says nothing about the agents that hs wrote from another source.
func TestSyncMuseSourceNeverRemovesOtherAgents(t *testing.T) {
	for _, own := range []bool{true, false} {
		base := syntheticHome(t)
		claudeAgent(t, base, "lead", "Text")
		claudeAgent(t, base, "writer", "Text")
		claudeSkill(t, base, "notes", "Text")
		others := []string{"opencode", "codex", "pi", "grok", "antigravity", "copilot", "devin-local", "omp"}
		var all []string
		for _, name := range others {
			all = append(all, "--target", name)
		}
		runSync(t, 0, with(all, "--source", "claude-code", "--prepare-pi-agents")...)
		agents := func() map[string]string {
			files := map[string]string{}
			for path, text := range tree(t, base) {
				if filepath.Base(filepath.Dir(path)) == "agents" && !strings.HasPrefix(path, museRoot(base)) {
					files[path] = text
				}
			}
			return files
		}
		before := agents()
		if len(before) != 2*len(others)+2+1 { // Claude Code's originals and one that OpenCode has
			t.Fatal(len(before), before)
		}
		museSkill(t, base, "fresh")
		if own {
			museAgent(t, base, "mine")
		}
		runSync(t, 3, with(all, "--source", "muse", "--prepare-pi-agents")...) // needs confirmation
		if own {
			// A linked skill is skipped too, but the agents are the reason to name.
			linked := filepath.Join(museRoot(base), "skills", "linked")
			if err := os.Symlink(filepath.Join(base, "elsewhere"), linked); err != nil {
				t.Fatal(err)
			}
			for _, name := range others {
				for _, extra := range [][]string{{"--switch-source"}, {"--switch-source", "--dry-run"}} {
					got := runSync(t, 3, with(extra, "--source", "muse", "--target", name, "--prune")...)
					if len(got.Errors) != 1 || got.Errors[0] != "cannot prune while Muse Code agents are not synced" || len(got.Operations) != 0 {
						t.Fatalf("%s %+v", name, got)
					}
				}
			}
			if err := os.Remove(linked); err != nil {
				t.Fatal(err)
			}
		}
		got := runSync(t, 0, with(all, "--source", "muse", "--switch-source", "--prepare-pi-agents")...)
		if got.Status != "synced" || count(got.Warnings, "hs keeps 16 agents from an earlier source, but does not update or remove them. "+museNote) != 1 {
			t.Fatalf("%+v", got)
		}
		if own != mentions(got.Warnings, "muse: agent `mine` is not synced from there") || own != (count(got.Warnings, museNote) == 1) {
			t.Fatal(got.Warnings)
		}
		readFile(t, filepath.Join(base, ".grok", "skills", "fresh", "SKILL.md"))
		code := 3
		if !own {
			code = 0
		}
		runSync(t, code, with(all, "--source", "muse", "--prune", "--prepare-pi-agents")...)
		if after := agents(); fmt.Sprint(after) != fmt.Sprint(before) {
			t.Fatal(own, after)
		}
		if ownedUnder(t, filepath.Join(base, ".grok", "agents")) != 2 {
			t.Fatal("ownership was dropped")
		}
		if _, err := os.Lstat(filepath.Join(base, ".grok", "skills", "notes")); os.IsNotExist(err) == own {
			t.Fatal("old skills are pruned only without unsynced agents", own, err)
		}
		// Skills from the earlier source are drift, but agents never are.
		stale := map[bool]int{true: len(others)}[own]
		status := runSync(t, code, with(all, "--source", "muse", "--status", "--prepare-pi-agents")...)
		if len(status.Operations) != 0 || len(status.Stale) != stale || slices.ContainsFunc(status.Stale, func(path string) bool { return filepath.Base(path) != "notes" }) {
			t.Fatalf("%+v", status)
		}
		// The earlier source takes over again, without conflicts.
		if got := runSync(t, 0, with(all, "--source", "claude-code", "--switch-source", "--prepare-pi-agents")...); len(got.Conflicts) != 0 || mentions(got.Warnings, "earlier source") {
			t.Fatalf("%+v", got)
		}
	}
}

func TestSyncMuseSourceDoesNotReadItsAgents(t *testing.T) {
	base := syntheticHome(t)
	museSkill(t, base, "notes")
	dir := filepath.Join(museRoot(base), "agents")
	for name, text := range map[string]string{"broken.md": "---\nmalformed", "python3-expert.md": "\x00\xff", "plain.md": "no frontmatter", "notes.txt": "x"} {
		writeFile(t, filepath.Join(dir, name), text)
	}
	want := []string{"broken", "plain", "python3-expert"}
	if os.Symlink(filepath.Join(base, "missing"), filepath.Join(dir, "linked.md")) == nil {
		want = append(want, "linked")
	}
	got := runSync(t, 0, "--source", "muse", "--target", "grok")
	if got.Status != "synced" || len(got.Completed) != 1 || count(got.Warnings, museNote) != 1 || mentions(got.Warnings, "`notes`") {
		t.Fatalf("%+v", got)
	}
	for _, name := range want {
		if count(got.Warnings, "muse: agent `"+name+"` is not synced from there") != 1 {
			t.Fatal(name, got.Warnings)
		}
	}
	if d := readDiagnostic(t, 0, "validate", "--source", "muse"); d.Status != "review" || !slices.ContainsFunc(d.Issues, func(f finding) bool { return f.Item == "plain" && f.Message == museNote }) {
		t.Fatalf("%+v", d)
	}
	readDiagnostic(t, 3, "validate", "--source", "muse", "--strict")
	if text := plainText(t, "inventory", "--source", "muse", "--verbose"); !strings.Contains(text, "agents/plain.md: "+museNote) {
		t.Fatal(text)
	}
	if text := runText(t, 0, "inventory", "--source", "muse", "--report"); !strings.Contains(text, `"unsynced_agents"`) || !strings.Contains(text, "agents/broken.md") {
		t.Fatal(text)
	}
	if text := runText(t, 2, "inventory", "--source", "claude-code", "--render-target", "muse"); !strings.Contains(text, museNote) {
		t.Fatal(text)
	}
	// A linked folder is not followed, and still counts as agents.
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(base, dir); err != nil {
		t.Skip(err)
	}
	if got := runSync(t, 0, "--source", "muse", "--target", "grok"); got.Status != "clean" || count(got.Warnings, museNote) != 1 {
		t.Fatalf("%+v", got)
	}
	runSync(t, 3, "--source", "muse", "--target", "grok", "--prune")
}

func TestSyncImportsWithMuseNameEveryAgent(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "lead", "Text")
	museSkill(t, base, "own")
	setSource(t, "muse")
	const only = "Claude Code has no skills to import, only agents (lead). " + museNote
	if got := runSync(t, 3, "--import-from", "claude-code"); len(got.Errors) != 1 || got.Errors[0] != only {
		t.Fatalf("%+v", got)
	}
	claudeSkill(t, base, "doctor", "Text")
	for _, args := range [][]string{{"--dry-run"}, nil, nil} {
		got := runSync(t, 0, with(args, "--import-from", "claude-code")...)
		if count(got.Warnings, "muse: agent `lead` is not imported there") != 1 || count(got.Warnings, museNote) != 1 {
			t.Fatalf("%+v", got)
		}
	}
	readFile(t, filepath.Join(museRoot(base), "skills", "doctor-custom", "SKILL.md"))
	if text := plainText(t, "--import-from", "claude-code"); !strings.Contains(text, "muse: agents not imported there: `lead`") {
		t.Fatal(text)
	}
	if _, err := os.Lstat(filepath.Join(museRoot(base), "agents")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	// The original name comes back in every other harness.
	runSync(t, 0, "--target", "grok")
	readFile(t, filepath.Join(base, ".grok", "skills", "doctor", "SKILL.md"))

	museAgent(t, base, "mine")
	setSource(t, "claude-code")
	got := runSync(t, 0, "--import-from", "muse")
	if count(got.Warnings, "muse: agent `mine` is not imported from there") != 1 || count(got.Warnings, museNote) != 1 {
		t.Fatalf("%+v", got)
	}
	readFile(t, filepath.Join(base, ".claude", "skills", "own", "SKILL.md"))
	empty := filepath.Join(base, "empty")
	writeFile(t, filepath.Join(empty, "agents", "mine.md"), "x")
	if got := runSync(t, 3, "--import-from", "muse", "--source-root", empty); len(got.Errors) != 1 || got.Errors[0] != "Muse Code has no skills to import, only agents (mine). "+museNote {
		t.Fatalf("%+v", got)
	}
}

func TestSyncMuseWatchKeepsRunningWithAgents(t *testing.T) {
	base := syntheticHome(t)
	museAgent(t, base, "mine")
	skill := filepath.Join(museSkill(t, base, "notes"), "SKILL.md")
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	output, done := make(watchOutput, 16), make(chan error, 1)
	go func() {
		done <- runWatch(ctx, filepath.Join(base, "state"), syncFlags{source: "muse", targets: targetNames{"grok"}, copy: true, workers: 1, machine: true}, output)
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	for _, body := range []string{"Body", "Second"} {
		if body == "Second" {
			writeFile(t, skill, "---\nname: notes\ndescription: x\n---\nSecond\n")
		}
		select {
		case msg := <-output:
			var r syncer.Report
			if json.Unmarshal(msg, &r) != nil || r.Status != "synced" || count(r.Warnings, "muse: agent `mine` is not synced from there") != 1 {
				t.Fatal(string(msg))
			}
		case err := <-done:
			done <- nil
			t.Fatalf("watch returned: %v", err)
		case <-ctx.Done():
			t.Fatal("watch timeout")
		}
		if text := readFile(t, filepath.Join(base, ".grok", "skills", "notes", "SKILL.md")); !strings.Contains(text, body) {
			t.Fatal(text)
		}
	}
}

// With agents in Muse Code, --prune is refused, so no advice may suggest it.
func TestSyncMuseSourcePruneAdvice(t *testing.T) {
	const first = "hs cannot clean up yet. Muse Code agents are not synced yet, so choose a source that has your agents first."
	base, root := oldFiles(t, retiredCase{name: "gemini", dir: ".gemini"})
	museAgent(t, base, "mine")
	setSource(t, "muse")
	for _, args := range [][]string{{"--switch-source"}, {"--target", "antigravity"}} {
		if got := runSync(t, 0, args...); !mentions(got.Warnings, "hs still owns 2 items in "+filepath.Join(root, "agents"), first) || mentions(got.Warnings, "hs --prune") {
			t.Fatalf("%+v", got)
		}
	}
	if err := os.Remove(filepath.Join(base, "bin", launcherFile("codex"))); err != nil {
		t.Fatal(err)
	}
	if got := runSync(t, 0, "--prune"); !mentions(got.Warnings, "nothing was cleaned. "+first) || mentions(got.Warnings, "hs --prune") || len(cursorFiles(t, root)) != 4 {
		t.Fatalf("%+v", got)
	}
}
