package cli

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"harness-sync/internal/syncer"
)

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

func TestSyncMuseAgentsAndSkills(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "general-purpose", "Use /doctor")
	claudeAgent(t, base, "workflow-subagent", "Work")
	path := claudeAgent(t, base, "python3-expert", "Inspect")
	writeFile(t, path, "---\nname: python3-expert\ndescription: Check\ntools: [Read]\n---\nInspect\n")
	claudeSkill(t, base, "doctor", "Text")
	setSource(t, "claude-code")
	mockLauncher(t, base, "muse")
	text := plainText(t, "--dry-run")
	if !strings.Contains(text, "agent `python3-expert`: Muse Code cannot disable delegation") || !strings.Contains(text, "doctor-custom") {
		t.Fatal(text)
	}
	got := runSync(t, 0)
	if len(got.Completed) != 4 || len(got.AgentRenames) != 3 || len(got.SkillRenames) != 1 {
		t.Fatal(got)
	}
	for name, body := range map[string]string{"general-purpose-custom": "Use /doctor", "workflow-subagent-custom": "Work", "python-three-expert": "Inspect"} {
		text := readFile(t, filepath.Join(museRoot(base), "agents", name+".md"))
		if !strings.Contains(text, `name: "`+name+`"`) || !strings.Contains(text, body) || strings.Contains(text, "subagent_spawn") {
			t.Fatal(text)
		}
		if body == "Inspect" && !strings.Contains(text, "tools: [read_file]") {
			t.Fatal(text)
		}
	}
	if got := runSync(t, 0, "--status"); got.Status != "clean" {
		t.Fatal(got)
	}
}

func TestSyncMusePreservesOverrides(t *testing.T) {
	base := syntheticHome(t)
	settings := filepath.Join(museRoot(base), "settings.json")
	const config = `{"schema_version":1,"agents":{"execution_capacity":1},"tools":{"web_fetch":{"enabled":false}}}`
	writeFile(t, settings, config)
	claudeAgent(t, base, "lead", "Original")
	args := []string{"--source", "claude-code", "--target", "muse"}
	runSync(t, 0, args...)
	path := filepath.Join(museRoot(base), "agents", "lead.md")
	body := readFile(t, path)
	if strings.Contains(body, "model:") || strings.Contains(body, "effort:") || strings.Contains(body, "tools:") {
		t.Fatal(body)
	}
	override := strings.Replace(body, "\n---\n", "\neffort: high\ntools: [read_file]\n---\n", 1)
	writeFile(t, path, override)
	claudeAgent(t, base, "lead", "Changed")
	got := runSync(t, 3, with(args, "--prune")...)
	if len(got.Conflicts) != 1 || got.Conflicts[0].Destination != path || readFile(t, path) != override || readFile(t, settings) != config {
		t.Fatal("sync did not protect local Muse overrides", got)
	}
}

func TestSyncMuseRefusesLinkedAgentsFolder(t *testing.T) {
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
	if got := runSync(t, 3, "--source", "claude-code", "--target", "muse"); len(got.Completed) != 0 {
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
			if !mentions(got.Warnings, "muse: Muse Code may also load your original `plan` from "+dir+"; a Muse Code setting can stop this") {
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

func TestSyncMusePruneAndUndo(t *testing.T) {
	base := syntheticHome(t)
	museAgent(t, base, "mine")
	museAgent(t, base, "keep")
	claudeAgent(t, base, "local", "Local")
	args := []string{"--source", "muse", "--target", "claude-code"}
	runSync(t, 0, args...)
	dir := filepath.Join(base, ".claude", "agents")
	out := filepath.Join(dir, "mine.md")
	before := readFile(t, out)
	source := filepath.Join(museRoot(base), "agents", "mine.md")
	writeFile(t, source, "---\nname: [bad]\n---\n")
	runSync(t, 3, with(args, "--prune")...)
	if readFile(t, out) != before {
		t.Fatal("invalid source caused removal")
	}
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	runSync(t, 0, with(args, "--prune")...)
	if _, err := os.Stat(out); !os.IsNotExist(err) || !strings.Contains(readFile(t, filepath.Join(dir, "local.md")), "Local") {
		t.Fatal("prune did not respect ownership", err)
	}
	a := answers{t: t}
	a.run(0, "rollback", "--json", "--yes")
	if readFile(t, out) != before {
		t.Fatal("rollback did not restore the synced agent")
	}
}

func TestSyncImportsFromMuseAgentsOnly(t *testing.T) {
	base := syntheticHome(t)
	museAgent(t, base, "mine")
	claudeAgent(t, base, "lead", "Lead")
	setSource(t, "claude-code")
	runSync(t, 0, "--import-from", "muse")
	if !strings.Contains(readFile(t, filepath.Join(base, ".claude", "agents", "mine.md")), "Body") {
		t.Fatal("missing imported prompt")
	}
}

func TestSyncMuseNamedDelegationIsGuidance(t *testing.T) {
	base := syntheticHome(t)
	dir := filepath.Join(base, ".config", "opencode", "agents")
	writeFile(t, filepath.Join(dir, "lead.md"), "---\ndescription: Lead\ndelegates: [general-purpose]\n---\nAsk @general-purpose.\n")
	writeFile(t, filepath.Join(dir, "general-purpose.md"), "---\ndescription: Help\n---\nHelp\n")
	got := runSync(t, 0, "--source", "opencode", "--target", "muse")
	body := readFile(t, filepath.Join(museRoot(base), "agents", "lead.md"))
	if !strings.Contains(body, "When delegating, use only these agents: `general-purpose-custom`") || !mentions(got.Warnings, "agent `lead`: Muse Code cannot limit delegation to `general-purpose-custom`") {
		t.Fatal(body, got.Warnings)
	}
}

func TestSyncMuseImportedDelegationGuidance(t *testing.T) {
	base := syntheticHome(t)
	museAgent(t, base, "mine")
	setSource(t, "muse")
	claudeAgent(t, base, "helper2", "Help")
	writeFile(t, filepath.Join(base, ".claude", "agents", "lead.md"), "---\nname: lead\ndescription: Lead\ntools: Read, Agent(helper2)\n---\nLead\n")
	got := runSync(t, 0, "--import-from", "claude-code")
	body := readFile(t, filepath.Join(museRoot(base), "agents", "lead.md"))
	if !strings.Contains(body, "When delegating, use only these agents: `helper-two`") || !mentions(got.Warnings, "cannot limit delegation to `helper-two`") {
		t.Fatal(body, got.Warnings)
	}
}

func TestDiffMuseStaleDigitName(t *testing.T) {
	base := syntheticHome(t)
	source := claudeAgent(t, base, "3d", "Numeric")
	claudeAgent(t, base, "three-d", "Literal")
	scope := []string{"--source", "claude-code", "--target", "muse"}
	runSync(t, 0, scope...)
	if err := os.Remove(source); err != nil {
		t.Fatal(err)
	}
	got := readDiagnostic(t, 0, append([]string{"diff", "--agent", "3d", "--prune"}, scope...)...)
	want := filepath.Join(museRoot(base), "agents", "three-d-custom.md")
	if len(got.Operations) != 1 || got.Operations[0].Destination != want || len(got.Unchanged) != 0 {
		t.Fatal(got)
	}
}

func TestSyncMuseSkippedDigitCollisionKeepsLastGoodCopy(t *testing.T) {
	base := syntheticHome(t)
	first := claudeAgent(t, base, "a-2", "First")
	claudeAgent(t, base, "a2", "Second")
	args := []string{"--source", "claude-code", "--target", "muse"}
	runSync(t, 0, args...)
	dir := filepath.Join(museRoot(base), "agents")
	path := filepath.Join(dir, "a-two.md")
	before := readFile(t, path)
	writeFile(t, first, "Missing frontmatter\n")
	claudeAgent(t, base, "a2", "Updated")
	runSync(t, 0, args...)
	if readFile(t, path) != before || !strings.Contains(readFile(t, filepath.Join(dir, "a-two-custom.md")), "Updated") {
		t.Fatal("the valid agent replaced its skipped sibling")
	}
}

func TestSyncMuseNewLiteralNameCannotTakeSkippedCopy(t *testing.T) {
	base := syntheticHome(t)
	source := claudeAgent(t, base, "a2", "Keep this")
	args := []string{"--source", "claude-code", "--target", "muse"}
	runSync(t, 0, args...)
	path := filepath.Join(museRoot(base), "agents", "a-two.md")
	before := readFile(t, path)
	writeFile(t, source, "Invalid\n")
	claudeAgent(t, base, "a-two", "Different")
	for _, flags := range [][]string{{"--dry-run"}, nil} {
		got := runSync(t, 3, with(args, flags...)...)
		if len(got.Conflicts) != 1 || got.Conflicts[0].Destination != path || len(got.Operations) > 0 || readFile(t, path) != before {
			t.Fatal(got)
		}
	}
	claudeAgent(t, base, "a2", "Restored")
	runSync(t, 0, args...)
	if !strings.Contains(readFile(t, path), "Different") || !strings.Contains(readFile(t, filepath.Join(filepath.Dir(path), "a-two-custom.md")), "Restored") {
		t.Fatal("repair did not separate the two agents")
	}
}

func TestSyncMuseLinkedDigitCollision(t *testing.T) {
	for _, source := range []string{"opencode", "claude-code"} {
		t.Run(source, func(t *testing.T) {
			base := syntheticHome(t)
			dir := filepath.Join(base, activeFolders[source], "agents")
			for _, name := range []string{"a2", "a-2"} {
				writeFile(t, filepath.Join(dir, name+".md"), "---\nname: "+name+"\ndescription: Check\n---\n"+name+"\n")
			}
			args := []string{"--source", source, "--target", "muse"}
			runSync(t, 0, args...)
			path := filepath.Join(dir, "a-2.md")
			linked := filepath.Join(base, "original")
			if err := os.Rename(path, linked); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(linked, path); err != nil {
				t.Skip(err)
			}
			got := runSync(t, 0, with(args, "--dry-run")...)
			if len(got.Operations) != 0 || len(got.AgentRenames) != 1 || got.AgentRenames[0].Name != "a-two-custom" {
				t.Fatal(got)
			}
		})
	}
}

func TestSyncMuseImportDoesNotHideAnotherSourceRoot(t *testing.T) {
	base := syntheticHome(t)
	claudeAgent(t, base, "python3", "Original")
	claudeSkill(t, base, "notes", "Original")
	museAgent(t, base, "mine")
	setSource(t, "muse")
	runSync(t, 0, "--import-from", "claude-code")
	other := filepath.Join(base, "other")
	museAgent(t, other, "python-three")
	museSkill(t, other, "notes")
	got := runSync(t, 3, "--source-root", museRoot(other), "--target", "claude-code", "--switch-source", "--dry-run")
	if len(got.Conflicts) != 1 || len(got.Operations) != 1 || filepath.Base(got.Operations[0].Destination) != "python-three.md" {
		t.Fatal(got)
	}
}

func TestSyncMuseWatchKeepsRunningWithAgents(t *testing.T) {
	base := syntheticHome(t)
	museAgent(t, base, "mine")
	agent := filepath.Join(museRoot(base), "agents", "mine.md")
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
			writeFile(t, agent, "---\nname: mine\ndescription: x\n---\nSecond\n")
		}
		select {
		case msg := <-output:
			var r syncer.Report
			if json.Unmarshal(msg, &r) != nil || r.Status != "synced" {
				t.Fatal(string(msg))
			}
		case err := <-done:
			done <- nil
			t.Fatalf("watch returned: %v", err)
		case <-ctx.Done():
			t.Fatal("watch timeout")
		}
		if text := readFile(t, filepath.Join(base, ".grok", "agents", "mine.md")); !strings.Contains(text, body) {
			t.Fatal(text)
		}
	}
}
