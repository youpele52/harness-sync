package cli

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"harness-sync/internal/agentname"
	"harness-sync/internal/syncer"
)

// useSkillNames makes Grok keep only these two skill names, so the tests do not
// depend on its real list. It changes a package variable, so never use it with t.Parallel.
func useSkillNames(t *testing.T) string {
	t.Helper()
	nameTable = agentname.Table{"grok": {agentname.Skill: {"plan": agentname.NativeSkill, "doctor": agentname.NativeSkill}}}
	t.Cleanup(func() { nameTable = nil })
	return syntheticHome(t)
}

func claudeSkill(t *testing.T, base, name, body string) string {
	t.Helper()
	dir := filepath.Join(base, ".claude", "skills", name)
	writeFile(t, filepath.Join(dir, "SKILL.md"), "---\r\nname: '"+name+"' # mine\r\ndescription: x\r\n---\r\n"+body+"\r\n")
	return dir
}

var grokScope = []string{"--source", "claude-code", "--target", "grok"}

func with(args []string, more ...string) []string { return append(slices.Clone(args), more...) }

func TestSyncSkillRenameIsAnOwnedCopyInOneTarget(t *testing.T) {
	base := useSkillNames(t)
	plan := claudeSkill(t, base, "plan", "Run /doctor, then $plan. See ../other.")
	claudeSkill(t, base, "other", "Nothing")
	claudeSkill(t, base, "doctor", "Check")
	claudeAgent(t, base, "lead", "Use the `plan` skill.")
	writeFile(t, filepath.Join(plan, "run.sh"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(plan, "run.sh"), 0700); err != nil {
		t.Fatal(err)
	}
	args := with(grokScope, "--target", "copilot")
	if text := runText(t, 0, with(args, "--dry-run")...); !strings.Contains(text, "Renamed skills") || !strings.Contains(text, "grok has its own `plan`; yours is `plan-custom` there.") {
		t.Fatal(text)
	}
	got := runSync(t, 0, args...)
	copied := filepath.Join(base, ".grok", "skills", "plan-custom")
	if len(got.SkillRenames) != 2 || len(got.AgentRenames) != 0 || got.SkillRenames[1] != (syncer.Rename{Target: "grok", SourceName: "plan", Name: "plan-custom", Reason: "native_skill", Destination: copied}) {
		t.Fatalf("%+v", got)
	}
	want := strings.Replace(readFile(t, filepath.Join(plan, "SKILL.md")), "'plan'", "'plan-custom'", 1)
	if text := readFile(t, filepath.Join(copied, "SKILL.md")); text != want || !strings.Contains(text, "'plan-custom' # mine\r\n") {
		t.Fatalf("%q", text)
	}
	if info, err := os.Lstat(copied); err != nil || !info.IsDir() {
		t.Fatal("not a copy", err)
	}
	if info, err := os.Stat(filepath.Join(copied, "run.sh")); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0100 == 0 {
		t.Fatal(info, err)
	}
	if runtime.GOOS != "windows" {
		for _, path := range []string{".grok/skills/other", ".copilot/skills/plan"} {
			if info, err := os.Lstat(filepath.Join(base, path)); err != nil || info.Mode()&os.ModeSymlink == 0 {
				t.Fatal(path, err)
			}
		}
	}
	for _, missing := range []string{".grok/skills/plan", ".grok/skills/doctor", ".copilot/skills/plan-custom"} {
		if _, err := os.Lstat(filepath.Join(base, missing)); !os.IsNotExist(err) {
			t.Fatal(missing, err)
		}
	}
	for _, warning := range []string{
		"grok: skill `plan` still mentions skill `doctor` (now `doctor-custom`); check its text",
		"grok: agent `lead` still mentions skill `plan` (now `plan-custom`); check its text",
		"grok: skill `plan` refers to a file outside its folder with `../`; its renamed copy may not find it",
	} {
		if n := strings.Count(strings.Join(got.Warnings, "\n"), warning); n != 1 {
			t.Fatalf("%d times: %s\n%s", n, warning, strings.Join(got.Warnings, "\n"))
		}
	}
	if again := runSync(t, 0, args...); again.Status != "clean" || len(again.SkillRenames) != 2 {
		t.Fatalf("%+v", again)
	}
	d := readDiagnostic(t, 0, append([]string{"validate"}, grokScope...)...)
	if n := len(slices.DeleteFunc(slices.Clone(d.Issues), func(f finding) bool { return f.Code != "renamed_skill" || f.Severity != "info" })); n != 2 {
		t.Fatalf("%d in %+v", n, d.Issues)
	}
}

func TestSyncSkillRenameFollowsEditsAndProtectsLocalOnes(t *testing.T) {
	base := useSkillNames(t)
	source := claudeSkill(t, base, "plan", "First")
	claudeSkill(t, base, "other", "Keep")
	copied := filepath.Join(base, ".grok", "skills", "plan-custom")
	file := filepath.Join(copied, "SKILL.md")
	runSync(t, 0, grokScope...)

	writeFile(t, filepath.Join(source, "notes.md"), "new")
	claudeSkill(t, base, "plan", "Second")
	if got := runSync(t, 3, with(grokScope, "--status")...); got.Status != "drift" || len(got.Operations) != 1 || got.Operations[0].Action != "update" {
		t.Fatalf("%+v", got)
	}
	runSync(t, 0, grokScope...)
	if text := readFile(t, file); !strings.Contains(text, "Second") || !strings.Contains(text, "plan-custom") || readFile(t, filepath.Join(copied, "notes.md")) != "new" {
		t.Fatal(text)
	}

	written := readFile(t, file)
	writeFile(t, file, "mine")
	claudeSkill(t, base, "plan", "Third")
	if got := runSync(t, 3, grokScope...); len(got.Conflicts) != 1 || got.Conflicts[0].Destination != copied || readFile(t, file) != "mine" {
		t.Fatalf("%+v", got)
	}
	writeFile(t, file, written)
	runSync(t, 0, grokScope...)

	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	mockLauncher(t, base, "grok") // hs --prune selects it, and the saved source
	setSource(t, "claude-code")
	const loads = "grok still loads plan-custom until you run hs --prune."
	if got := runSync(t, 0, grokScope...); !slices.Contains(got.Warnings, loads) || !slices.Equal(got.Stale, []string{copied}) {
		t.Fatalf("%+v", got)
	}
	runSync(t, 0, with(grokScope, "--prune")...)
	if _, err := os.Lstat(copied); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	a := answers{t: t}
	a.run(0, "rollback", "--json", "--yes")
	if text := readFile(t, file); !strings.Contains(text, "Third") {
		t.Fatal(text)
	}
}

func TestSyncSkillRenameRefusesUnsafeSourcesBeforeWriting(t *testing.T) {
	for name, change := range map[string]func(dir string) (file string){
		"unusual YAML": func(dir string) string {
			writeFile(t, filepath.Join(dir, "SKILL.md"), "---\nname: &n plan\ndescription: *n\n---\nBody\n")
			return filepath.Join(dir, "SKILL.md")
		},
		"inner symlink": func(dir string) string {
			if err := os.Symlink("SKILL.md", filepath.Join(dir, "other.md")); err != nil {
				t.Skip(err)
			}
			return "plan/other.md"
		},
	} {
		t.Run(name, func(t *testing.T) {
			base := useSkillNames(t)
			claudeSkill(t, base, "other", "Fine")
			file := change(claudeSkill(t, base, "plan", "Body"))
			for _, args := range [][]string{with(grokScope, "--dry-run"), grokScope} {
				if got := runSync(t, 3, args...); !strings.Contains(strings.Join(got.Errors, " "), file) || len(got.Completed) != 0 {
					t.Fatalf("%+v", got)
				}
			}
			for _, path := range []string{filepath.Join(base, ".grok", "skills"), syncStatePath(t)} {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatal("written:", path, err)
				}
			}
			d := readDiagnostic(t, 3, append([]string{"validate"}, grokScope...)...)
			if !slices.ContainsFunc(d.Issues, func(f finding) bool { return f.Code == "assets" && strings.Contains(f.Message, file) }) {
				t.Fatalf("%+v", d.Issues)
			}
		})
	}
}

func TestSyncSkillRenameImportsAndOrigins(t *testing.T) {
	base := useSkillNames(t)
	original := claudeSkill(t, base, "plan", "From Claude")
	writeFile(t, filepath.Join(base, ".grok", "skills", "local", "SKILL.md"), "---\nname: local\ndescription: x\n---\nLocal\n")
	setSource(t, "grok")
	if got := runSync(t, 0, "--import-from", "claude-code"); len(got.SkillRenames) != 1 || got.SkillRenames[0].Name != "plan-custom" {
		t.Fatalf("%+v", got)
	}
	if text := readFile(t, syncStatePath(t)); !strings.Contains(text, `"original_name":"plan"`) {
		t.Fatal(text)
	}
	if got := runSync(t, 0, "--import-from", "claude-code"); len(got.Completed) != 0 {
		t.Fatalf("%+v", got)
	}
	before := readFile(t, filepath.Join(original, "SKILL.md"))
	got := runSync(t, 0, "--target", "claude-code", "--target", "copilot")
	if len(got.SkillRenames) != 1 || got.SkillRenames[0].Target != "copilot" || got.SkillRenames[0].Name != "plan" || got.SkillRenames[0].Reason != "original_name" || !slices.Contains(got.Warnings, "preserved original claude-code item: plan-custom") {
		t.Fatalf("%+v", got)
	}
	if text := readFile(t, filepath.Join(base, ".copilot", "skills", "plan", "SKILL.md")); text != before {
		t.Fatalf("%q", text)
	}
	if _, err := os.Lstat(filepath.Join(base, ".claude", "skills", "plan-custom")); !os.IsNotExist(err) || readFile(t, filepath.Join(original, "SKILL.md")) != before {
		t.Fatal("sent back to its origin", err)
	}
}

func TestSyncSkillRenameCopyIsNeverImportedBack(t *testing.T) {
	base := useSkillNames(t)
	claudeSkill(t, base, "plan", "Body")
	runSync(t, 0, grokScope...)
	file := filepath.Join(base, ".grok", "skills", "plan-custom", "SKILL.md")
	writeFile(t, filepath.Join(base, ".grok", "skills", "local", "SKILL.md"), "---\nname: local\ndescription: x\n---\nLocal\n")
	writeFile(t, file, readFile(t, file)+"edited\n")
	setSource(t, "opencode")
	runSync(t, 0, "--import-from", "grok")
	skills := filepath.Join(base, ".config", "opencode", "skills")
	readFile(t, filepath.Join(skills, "local", "SKILL.md"))
	for _, name := range []string{"plan", "plan-custom"} {
		if _, err := os.Lstat(filepath.Join(skills, name)); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
}

func TestSyncSkillRenameShiftsAndExclusions(t *testing.T) {
	base := useSkillNames(t)
	claudeSkill(t, base, "plan", "Mine")
	own := claudeSkill(t, base, "plan-custom", "Own")
	folders := func() []string {
		entries, err := os.ReadDir(filepath.Join(base, ".grok", "skills"))
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return names
	}
	runSync(t, 0, grokScope...)
	if !slices.Equal(folders(), []string{"plan-custom", "plan-custom-2"}) {
		t.Fatal(folders())
	}
	// An older link cannot become a copy, so the renamed skill keeps its name.
	if err := os.RemoveAll(own); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if got := runSync(t, 0, grokScope...); len(got.Conflicts) != 0 || got.SkillRenames[0].Name != "plan-custom-2" {
			t.Fatalf("%+v", got)
		}
		runSync(t, 0, with(grokScope, "--prune")...)
	}
	runSync(t, 0, grokScope...)
	runSync(t, 0, with(grokScope, "--prune")...)
	if !slices.Equal(folders(), []string{"plan-custom"}) {
		t.Fatal(folders())
	}
	// A skill that is only excluded for now keeps its renamed copy.
	claudeSkill(t, base, "other", "Fine")
	claudeSkill(t, base, "plan", "Needs browser_click")
	if got := runSync(t, 0, with(grokScope, "--prune")...); slices.Contains(got.Stale, filepath.Join(base, ".grok", "skills", "plan-custom")) {
		t.Fatalf("%+v", got)
	}
	if !slices.Equal(folders(), []string{"other", "plan-custom"}) {
		t.Fatal(folders())
	}
}

func TestDiffSkillFindsRenamedCopies(t *testing.T) {
	base := useSkillNames(t)
	source := claudeSkill(t, base, "plan", "First")
	claudeSkill(t, base, "other", "Other")
	copied := filepath.Join(base, ".grok", "skills", "plan-custom")
	for _, name := range []string{"plan", "plan-custom"} {
		d := readDiagnostic(t, 0, with(append([]string{"diff"}, grokScope...), "--skill", name, "--full")...)
		if len(d.Operations) != 1 || d.Operations[0].Destination != copied || len(d.Details) != 1 || !strings.Contains(d.Details[0].Text, "SKILL.md") {
			t.Fatalf("%s: %+v", name, d)
		}
	}
	runSync(t, 0, grokScope...)
	if err := os.RemoveAll(source); err != nil {
		t.Fatal(err)
	}
	if d := readDiagnostic(t, 0, with(append([]string{"diff"}, grokScope...), "--skill", "plan")...); !slices.Equal(d.Stale, []string{copied}) {
		t.Fatalf("%+v", d)
	}
}

func TestSyncSkillNamesAreBuiltInOnlyForOmpAgents(t *testing.T) {
	if nameTable != nil {
		t.Fatal("a test left its name table behind")
	}
	base := syntheticHome(t)
	for _, name := range []string{"plan", "reviewer", "doctor"} {
		claudeSkill(t, base, name, "Body")
	}
	args := []string{"--source", "claude-code"}
	for _, target := range []string{"opencode", "codex", "grok", "antigravity", "copilot", "devin-local", "omp"} { // Muse Code has both names
		args = append(args, "--target", target)
	}
	got := runSync(t, 0, args...)
	copies := map[string]bool{}
	for _, op := range got.Operations {
		copies[op.Kind] = true
	}
	want := map[string]bool{"link": true}
	if runtime.GOOS == "windows" {
		want = map[string]bool{"copy": true}
	}
	if len(got.SkillRenames) != 0 || !maps.Equal(copies, want) {
		t.Fatalf("%v %+v", copies, got.SkillRenames)
	}
}
